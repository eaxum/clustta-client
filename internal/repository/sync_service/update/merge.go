package update

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"clustta/internal/repository"
	"clustta/internal/repository/models"
	pb "clustta/internal/repository/repositorypb"
	"clustta/internal/utils"

	"github.com/jmoiron/sqlx"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const ContractVersion = 1

var (
	ErrStaleReplica    = errors.New("stale replica generation or token")
	ErrInvalidSnapshot = errors.New("invalid replica snapshot")
)

type tableSpec struct {
	name  string
	field protoreflect.FieldNumber
}

// Reference order matches host replica/records.go.
var syncTables = []tableSpec{
	{"role", 10}, {"user", 9}, {"status", 7}, {"tag", 15}, {"collection_type", 11}, {"asset_type", 3}, {"dependency_type", 8},
	{"collection", 12}, {"collection_assignee", 13}, {"asset", 2}, {"asset_checkpoint", 4}, {"asset_tag", 16}, {"asset_checkpoint_tag", 26},
	{"asset_dependency", 5}, {"collection_dependency", 6}, {"template", 14}, {"workflow", 17}, {"workflow_collection", 19}, {"workflow_asset", 20}, {"workflow_link", 18},
	{"integration_project", 22}, {"integration_collection_mapping", 23}, {"integration_asset_mapping", 24},
}

var localOnlyConfigs = map[string]bool{
	"working_dir":    true,
	"last_sync_time": true,
	"remote":         true,
	"project_id":     true,
	"version":        true,
	"studio_name":    true,
	"server_name":    true,
	"sync_token":     true,
}

type ReplicaState struct {
	AccountID          string `db:"account_id"`
	ProjectID          string `db:"project_id"`
	AppliedSyncToken   string `db:"applied_sync_token"`
	AppliedCursor      string `db:"applied_cursor"`
	ReplicaGeneration  int64  `db:"replica_generation"`
	HasDeferredUpdates bool   `db:"has_deferred_updates"`
	EffectiveRoleJSON  string `db:"effective_role_json"`
	AccessRevoked      bool   `db:"access_revoked"`
	UpdatedAt          int64  `db:"updated_at"`
}

type ApplyResult struct {
	Applied    bool
	Skipped    int
	Conflicts  int
	Deferred   bool
	SyncToken  string
	Generation int64
}

type colSpec struct {
	field protoreflect.FieldDescriptor
	name  string
}

func columnName(scope, name string) string {
	switch scope + "." + name {
	case "asset_checkpoint.author_uid":
		return "author_id"
	case "user.role", "workflow_collection.parent_id", "workflow_link.linked_workflow_name", "workflow_asset.workflow_collection_id", "collection.collection_path":
		return ""
	}
	if name == "synced" {
		return ""
	}
	return name
}

func tableColumns(scope string, desc protoreflect.MessageDescriptor) []colSpec {
	fields := desc.Fields()
	cols := make([]colSpec, 0, fields.Len())
	for i := 0; i < fields.Len(); i++ {
		f := fields.Get(i)
		if name := columnName(scope, string(f.Name())); name != "" {
			cols = append(cols, colSpec{f, name})
		}
	}
	return cols
}

func LoadReplicaState(tx *sqlx.Tx, accountID, projectID string) (ReplicaState, bool, error) {
	var state ReplicaState
	err := tx.Get(&state, `SELECT * FROM replica_state WHERE account_id = ? AND project_id = ?`, accountID, projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return ReplicaState{AccountID: accountID, ProjectID: projectID}, false, nil
	}
	if err != nil {
		return ReplicaState{}, false, err
	}
	return state, true, nil
}

func BumpReplicaGeneration(tx *sqlx.Tx, accountID, projectID string) error {
	now := utils.GetEpochTime()
	_, err := tx.Exec(`
		INSERT INTO replica_state (account_id, project_id, applied_cursor, replica_generation, updated_at)
		VALUES (?, ?, '', 1, ?)
		ON CONFLICT(account_id, project_id) DO UPDATE SET
			applied_cursor = '',
			replica_generation = replica_state.replica_generation + 1,
			updated_at = excluded.updated_at
	`, accountID, projectID, now)
	return err
}

// ClearReplicaLocalState drops local conflict, pending publish, baseline, and visibility state
// and resets replica_state so the next snapshot cleanly re-seeds the replica.
func ClearReplicaLocalState(tx *sqlx.Tx, accountID, projectID string) error {
	if _, err := tx.Exec("DELETE FROM replica_conflict WHERE account_id = ?", accountID); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM replica_pending_publish WHERE account_id = ? AND project_id = ?", accountID, projectID); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM replica_baseline WHERE account_id = ?", accountID); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM replica_visibility WHERE account_id = ?", accountID); err != nil {
		return err
	}
	now := utils.GetEpochTime()
	_, err := tx.Exec(`
		INSERT INTO replica_state (
			account_id, project_id, applied_cursor, replica_generation,
			has_deferred_updates, access_revoked, updated_at
		) VALUES (?, ?, '', 1, 0, 0, ?)
		ON CONFLICT(account_id, project_id) DO UPDATE SET
			applied_cursor = '',
			has_deferred_updates = 0,
			access_revoked = 0,
			replica_generation = replica_state.replica_generation + 1,
			updated_at = excluded.updated_at
	`, accountID, projectID, now)
	return err
}

func SetAccessRevoked(tx *sqlx.Tx, accountID, projectID string, revoked bool) error {
	now := utils.GetEpochTime()
	val := 0
	if revoked {
		val = 1
	}
	_, err := tx.Exec(`
		INSERT INTO replica_state (account_id, project_id, replica_generation, access_revoked, updated_at)
		VALUES (?, ?, 1, ?, ?)
		ON CONFLICT(account_id, project_id) DO UPDATE SET
			access_revoked = excluded.access_revoked,
			replica_generation = replica_state.replica_generation + 1,
			updated_at = excluded.updated_at
	`, accountID, projectID, val, now)
	return err
}

func HasDeferredOrPendingState(tx *sqlx.Tx, accountID, projectID string) (bool, error) {
	state, found, err := LoadReplicaState(tx, accountID, projectID)
	if err != nil {
		return false, err
	}
	if found && state.HasDeferredUpdates {
		return true, nil
	}
	var count int
	if err := tx.Get(&count, "SELECT COUNT(*) FROM replica_conflict WHERE account_id = ?", accountID); err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	if err := tx.Get(&count, "SELECT COUNT(*) FROM replica_pending_publish WHERE account_id = ? AND project_id = ?", accountID, projectID); err != nil {
		return false, err
	}
	return count > 0, nil
}

// ExpectedMarker guards ApplyChanges against concurrent local token or generation changes,
// including when Generation is 0 (initial sync).
type ExpectedMarker struct {
	Check      bool
	SyncToken  string
	Generation int64
}

// ApplyChanges applies an up-to-date marker, full snapshot fallback, or
// incremental changelog batch atomically with cursor advancement.
func ApplyChanges(
	ctx context.Context,
	tx *sqlx.Tx,
	accountID, projectID string,
	resp *pb.ReplicaChangesResponse,
	expected ExpectedMarker,
) (ApplyResult, error) {
	if err := validateChangesResponse(resp, accountID, projectID); err != nil {
		return ApplyResult{}, err
	}
	state, _, err := LoadReplicaState(tx, accountID, projectID)
	if err != nil {
		return ApplyResult{}, err
	}
	localToken, err := utils.GetProjectSyncToken(tx)
	if err != nil {
		return ApplyResult{}, err
	}
	if expected.Check {
		if state.ReplicaGeneration != expected.Generation {
			return ApplyResult{}, ErrStaleReplica
		}
		if expected.SyncToken != "" && localToken != expected.SyncToken {
			return ApplyResult{}, ErrStaleReplica
		}
	}

	isSnapshot := false
	switch resp.Mode {
	case pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_UP_TO_DATE:
		if resp.SyncToken == localToken {
			return ApplyResult{SyncToken: resp.SyncToken, Generation: state.ReplicaGeneration}, nil
		}
		if err := utils.SetProjectSyncToken(tx, resp.SyncToken); err != nil {
			return ApplyResult{}, err
		}
		nextGen := state.ReplicaGeneration + 1
		now := utils.GetEpochTime()
		if _, err := tx.Exec(`
			INSERT INTO replica_state (
				account_id, project_id, applied_sync_token, applied_cursor, replica_generation,
				has_deferred_updates, effective_role_json, access_revoked, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?)
			ON CONFLICT(account_id, project_id) DO UPDATE SET
				applied_sync_token = excluded.applied_sync_token,
				replica_generation = excluded.replica_generation,
				access_revoked = 0,
				updated_at = excluded.updated_at
		`, accountID, projectID, resp.SyncToken, state.AppliedCursor, nextGen, boolInt(state.HasDeferredUpdates), state.EffectiveRoleJSON, now); err != nil {
			return ApplyResult{}, err
		}
		return ApplyResult{SyncToken: resp.SyncToken, Generation: nextGen, Deferred: state.HasDeferredUpdates}, nil
	case pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_SNAPSHOT:
		isSnapshot = true
	case pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_INCREMENTAL:
	default:
		return ApplyResult{}, fmt.Errorf("%w: unsupported changes mode %v", ErrInvalidSnapshot, resp.Mode)
	}

	result := ApplyResult{SyncToken: resp.SyncToken}
	acceptedCollections := []models.Collection{}
	acceptedAssets := []models.Asset{}
	deferred := map[string]map[string]bool{}
	markDeferred := func(scope, id string) {
		if deferred[scope] == nil {
			deferred[scope] = map[string]bool{}
		}
		deferred[scope][id] = true
	}
	payload := resp.Data
	if payload == nil {
		payload = &pb.ProjectData{}
	}
	dataMsg := payload.ProtoReflect()

	for _, t := range syncTables {
		field := dataMsg.Descriptor().Fields().ByNumber(t.field)
		list := dataMsg.Get(field).List()
		if list.Len() == 0 {
			continue
		}
		items := make([]protoreflect.Message, list.Len())
		for i := 0; i < list.Len(); i++ {
			items[i] = list.Get(i).Message()
		}
		if t.name == "collection" {
			items = sortCollectionsByDepth(items)
		} else if t.name == "asset_checkpoint" {
			items = sortCheckpointsBySource(items)
		}
		for _, item := range items {
			if err := ctx.Err(); err != nil {
				return ApplyResult{}, err
			}
			id := item.Get(item.Descriptor().Fields().ByName("id")).String()
			if !isSnapshot {
				if _, err := tx.Exec(
					"INSERT OR IGNORE INTO replica_visibility (account_id, scope, entity_id) VALUES (?, ?, ?)",
					accountID, t.name, id,
				); err != nil {
					return ApplyResult{}, err
				}
			}
			if hasDeferredParent(t.name, item, deferred) {
				markDeferred(t.name, id)
				result.Skipped++
				continue
			}
			applied, skipped, err := mergeRow(ctx, tx, accountID, t, item, &result)
			if err != nil {
				return ApplyResult{}, fmt.Errorf("merge %s: %w", t.name, err)
			}
			if skipped {
				markDeferred(t.name, id)
			}
			if applied {
				result.Applied = true
				if t.name == "collection" {
					acceptedCollections = append(acceptedCollections, pbCollectionToModel(item))
				} else if t.name == "asset" {
					acceptedAssets = append(acceptedAssets, pbAssetToModel(item))
				}
			}
		}
	}

	if err := applyRemoteDeletions(ctx, tx, accountID, resp.Deletions, &result); err != nil {
		return ApplyResult{}, err
	}
	if isSnapshot {
		completeScopes := make(map[string]bool, len(resp.CompleteScopes))
		for _, s := range resp.CompleteScopes {
			completeScopes[s] = true
		}
		visibleByScope := map[string]map[string]bool{}
		for _, key := range resp.VisibleEntities {
			if visibleByScope[key.Scope] == nil {
				visibleByScope[key.Scope] = map[string]bool{}
			}
			visibleByScope[key.Scope][key.Id] = true
		}
		if err := applyVisibilityReconciliation(ctx, tx, accountID, completeScopes, visibleByScope, &result); err != nil {
			return ApplyResult{}, err
		}
	} else {
		for _, d := range resp.Deletions {
			if _, err := tx.Exec(
				"DELETE FROM replica_visibility WHERE account_id = ? AND scope = ? AND entity_id = ?",
				accountID, d.TableName, d.Id,
			); err != nil {
				return ApplyResult{}, err
			}
		}
	}
	if len(resp.Settings) > 0 {
		if err := applySnapshotSettings(tx, accountID, resp.Settings, &result); err != nil {
			return ApplyResult{}, err
		}
	}
	if len(acceptedCollections) > 0 || len(acceptedAssets) > 0 {
		if err := repository.RecordPendingPathUpdates(tx, acceptedCollections, acceptedAssets, false); err != nil {
			return ApplyResult{}, err
		}
	}
	if err := repository.ReconcilePendingPathUpdates(tx); err != nil {
		return ApplyResult{}, err
	}
	if err := utils.SetProjectSyncToken(tx, resp.SyncToken); err != nil {
		return ApplyResult{}, err
	}
	preservedRoleJSON := ""
	if !isSnapshot && resp.EffectiveRole == nil {
		preservedRoleJSON = state.EffectiveRoleJSON
	}
	if err := saveReplicaState(tx, accountID, projectID, resp.SyncToken, resp.Cursor, resp.EffectiveRole, preservedRoleJSON, state.ReplicaGeneration+1, &result); err != nil {
		return ApplyResult{}, err
	}
	return result, nil
}

func validateChangesResponse(resp *pb.ReplicaChangesResponse, accountID, projectID string) error {
	if resp == nil || resp.ContractVersion != ContractVersion {
		return fmt.Errorf("%w: unsupported contract version", ErrInvalidSnapshot)
	}
	if resp.ProjectId == "" || resp.SyncToken == "" {
		return fmt.Errorf("%w: missing project id or sync token", ErrInvalidSnapshot)
	}
	if projectID != "" && resp.ProjectId != projectID {
		return fmt.Errorf("%w: project mismatch", ErrInvalidSnapshot)
	}
	if accountID != "" && resp.VisibilitySubject != "" && resp.VisibilitySubject != accountID {
		return fmt.Errorf("%w: visibility subject mismatch", ErrInvalidSnapshot)
	}
	if resp.Mode == pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_SNAPSHOT {
		live := map[string]map[string]bool{}
		for _, k := range resp.VisibleEntities {
			if live[k.Scope] == nil {
				live[k.Scope] = map[string]bool{}
			}
			live[k.Scope][k.Id] = true
		}
		for _, d := range resp.Deletions {
			if live[d.TableName][d.Id] {
				return fmt.Errorf("%w: contradictory live row and deletion for %s/%s", ErrInvalidSnapshot, d.TableName, d.Id)
			}
		}
	}
	return nil
}

func saveReplicaState(
	tx *sqlx.Tx,
	accountID, projectID, syncToken, cursor string,
	effectiveRole *pb.Role,
	preservedRoleJSON string,
	generation int64,
	result *ApplyResult,
) error {
	roleJSON := preservedRoleJSON
	if effectiveRole != nil {
		if b, err := json.Marshal(effectiveRole); err == nil {
			roleJSON = string(b)
		}
	}
	result.Deferred = result.Skipped > 0
	result.Generation = generation
	now := utils.GetEpochTime()
	_, err := tx.Exec(`
		INSERT INTO replica_state (
			account_id, project_id, applied_sync_token, applied_cursor, replica_generation,
			has_deferred_updates, effective_role_json, access_revoked, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?)
		ON CONFLICT(account_id, project_id) DO UPDATE SET
			applied_sync_token = excluded.applied_sync_token,
			applied_cursor = excluded.applied_cursor,
			replica_generation = excluded.replica_generation,
			has_deferred_updates = excluded.has_deferred_updates,
			effective_role_json = excluded.effective_role_json,
			access_revoked = 0,
			updated_at = excluded.updated_at
	`, accountID, projectID, syncToken, cursor, result.Generation, boolInt(result.Deferred), roleJSON, now)
	return err
}

func mergeRow(ctx context.Context, tx *sqlx.Tx, accountID string, t tableSpec, remote protoreflect.Message, result *ApplyResult) (applied bool, skipped bool, err error) {
	scope := t.name
	id := remote.Get(remote.Descriptor().Fields().ByName("id")).String()
	if id == "" {
		return false, false, fmt.Errorf("empty %s id", scope)
	}
	remoteBlob, err := proto.MarshalOptions{Deterministic: true}.Marshal(remote.Interface())
	if err != nil {
		return false, false, err
	}
	remoteMtime := int64(0)
	if f := remote.Descriptor().Fields().ByName("mtime"); f != nil {
		remoteMtime = remote.Get(f).Int()
	}

	// Preserve local unsynced tombstones.
	var tombSynced sql.NullBool
	err = tx.Get(&tombSynced, "SELECT synced FROM tomb WHERE id = ? AND table_name = ?", id, scope)
	if err == nil && tombSynced.Valid && !tombSynced.Bool {
		result.Skipped++
		return false, true, nil
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, false, err
	}

	var localExists bool
	var localSynced bool
	err = tx.QueryRow("SELECT synced FROM "+scope+" WHERE id = ?", id).Scan(&localSynced)
	if err == nil {
		localExists = true
	} else if !errors.Is(err, sql.ErrNoRows) {
		return false, false, err
	}

	baseBlob, hasBase, err := loadBaseline(tx, accountID, scope, id)
	if err != nil {
		return false, false, err
	}

	if !localExists {
		if err := writeCanonicalRow(ctx, tx, scope, remote); err != nil {
			if isDeferrableConstraintError(err) {
				result.Skipped++
				return false, true, nil
			}
			return false, false, err
		}
		if err := saveBaseline(tx, accountID, scope, id, remoteBlob, remoteMtime); err != nil {
			return false, false, err
		}
		if err := clearConflict(tx, accountID, scope, id); err != nil {
			return false, false, err
		}
		return true, false, nil
	}

	// Remote authorization state overrides local unsynced edits immediately.
	if !localSynced && scope == "role" {
		if err := writeCanonicalRow(ctx, tx, scope, remote); err != nil {
			if isDeferrableConstraintError(err) {
				result.Skipped++
				return false, true, nil
			}
			return false, false, err
		}
		if err := saveBaseline(tx, accountID, scope, id, remoteBlob, remoteMtime); err != nil {
			return false, false, err
		}
		if err := clearConflict(tx, accountID, scope, id); err != nil {
			return false, false, err
		}
		return true, false, nil
	}
	if !localSynced && scope == "user" {
		roleID := remote.Get(remote.Descriptor().Fields().ByName("role_id")).String()
		if _, err := tx.Exec("UPDATE user SET role_id = ? WHERE id = ?", roleID, id); err != nil {
			return false, false, err
		}
		result.Skipped++
		return true, true, nil
	}

	if !localSynced {
		localBlob, exists, rerr := readCurrentRowBlob(ctx, tx, t, id)
		if rerr != nil {
			return false, false, rerr
		}
		if exists && rowsSemanticallyEqual(t, localBlob, remoteBlob) {
			if err := writeCanonicalRow(ctx, tx, scope, remote); err != nil {
				return false, false, err
			}
			if err := saveBaseline(tx, accountID, scope, id, remoteBlob, remoteMtime); err != nil {
				return false, false, err
			}
			if err := clearConflict(tx, accountID, scope, id); err != nil {
				return false, false, err
			}
			return true, false, nil
		}
		conflictBase, _, _, hasConflict, cerr := loadConflict(tx, accountID, scope, id)
		if cerr != nil {
			return false, false, cerr
		}
		// Keep unresolved intent if a conflict exists even when server reverts to the original base.
		if !hasConflict && hasBase && rowsSemanticallyEqual(t, baseBlob, remoteBlob) {
			result.Skipped++
			return false, true, nil
		}
		baseToStore := baseBlob
		if hasConflict && len(conflictBase) > 0 {
			baseToStore = conflictBase
		}
		if err := recordConflict(tx, accountID, scope, id, baseToStore, remoteBlob, false); err != nil {
			return false, false, err
		}
		result.Conflicts++
		result.Skipped++
		return false, true, nil
	}

	// First snapshot without a baseline: compare normalized local row before overwriting.
	if !hasBase && scope != "role" && scope != "user" {
		localBlob, exists, rerr := readCurrentRowBlob(ctx, tx, t, id)
		if rerr != nil {
			return false, false, rerr
		}
		if exists && rowsSemanticallyEqual(t, localBlob, remoteBlob) {
			if !bytes.Equal(localBlob, remoteBlob) {
				if err := writeCanonicalRow(ctx, tx, scope, remote); err != nil {
					if isDeferrableConstraintError(err) {
						result.Skipped++
						return false, true, nil
					}
					return false, false, err
				}
			}
			if err := saveBaseline(tx, accountID, scope, id, remoteBlob, remoteMtime); err != nil {
				return false, false, err
			}
			if err := clearConflict(tx, accountID, scope, id); err != nil {
				return false, false, err
			}
			return false, false, nil
		}
		if err := recordConflict(tx, accountID, scope, id, nil, remoteBlob, false); err != nil {
			return false, false, err
		}
		result.Conflicts++
		result.Skipped++
		return false, true, nil
	}

	// Local row is clean: apply canonical server state when different from baseline.
	if hasBase && bytes.Equal(baseBlob, remoteBlob) {
		return false, false, nil
	}
	if err := writeCanonicalRow(ctx, tx, scope, remote); err != nil {
		if isDeferrableConstraintError(err) {
			result.Skipped++
			return false, true, nil
		}
		return false, false, err
	}
	if err := saveBaseline(tx, accountID, scope, id, remoteBlob, remoteMtime); err != nil {
		return false, false, err
	}
	if err := clearConflict(tx, accountID, scope, id); err != nil {
		return false, false, err
	}
	return true, false, nil
}

func writeCanonicalRow(ctx context.Context, tx *sqlx.Tx, scope string, row protoreflect.Message) error {
	cols := tableColumns(scope, row.Descriptor())
	id := row.Get(row.Descriptor().Fields().ByName("id")).String()
	colNames := make([]string, 0, len(cols)+1)
	placeholders := make([]string, 0, len(cols)+1)
	updates := make([]string, 0, len(cols)+1)
	args := make([]any, 0, len(cols)+1)
	for _, col := range cols {
		colNames = append(colNames, col.name)
		placeholders = append(placeholders, "?")
		args = append(args, fieldSQLValue(scope, row, col))
		if col.name != "id" {
			updates = append(updates, fmt.Sprintf("%s = excluded.%s", col.name, col.name))
		}
	}
	colNames = append(colNames, "synced")
	placeholders = append(placeholders, "1")
	updates = append(updates, "synced = 1")

	query := fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s) ON CONFLICT(id) DO UPDATE SET %s",
		scope,
		strings.Join(colNames, ", "),
		strings.Join(placeholders, ", "),
		strings.Join(updates, ", "),
	)
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	if scope == "user" {
		if err := repository.RemoveItemFromTomb(tx, id, "user"); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, fmt.Sprintf("UPDATE %s SET synced = 1 WHERE id = ? AND synced != 1", scope), id)
	return err
}

func applyRemoteDeletions(ctx context.Context, tx *sqlx.Tx, accountID string, deletions []*pb.Tomb, result *ApplyResult) error {
	if len(deletions) == 0 {
		return nil
	}
	order := make(map[string]int, len(syncTables))
	for i, t := range syncTables {
		order[t.name] = len(syncTables) - i
	}
	byScope := make(map[string][]*pb.Tomb)
	for _, d := range deletions {
		if _, ok := order[d.TableName]; !ok {
			continue
		}
		byScope[d.TableName] = append(byScope[d.TableName], d)
	}
	for i := len(syncTables) - 1; i >= 0; i-- {
		scope := syncTables[i].name
		for _, d := range byScope[scope] {
			if err := ctx.Err(); err != nil {
				return err
			}
			var tombSynced bool
			tombErr := tx.Get(&tombSynced, "SELECT synced FROM tomb WHERE id = ? AND table_name = ?", d.Id, scope)
			if tombErr == nil && !tombSynced {
				result.Skipped++
				continue
			}
			var rowSynced bool
			rowErr := tx.Get(&rowSynced, "SELECT synced FROM "+scope+" WHERE id = ?", d.Id)
			if rowErr == nil && !rowSynced {
				baseBlob, _, _ := loadBaseline(tx, accountID, scope, d.Id)
				if err := recordConflict(tx, accountID, scope, d.Id, baseBlob, nil, true); err != nil {
					return err
				}
				result.Conflicts++
				result.Skipped++
				continue
			}
			if rowErr == nil {
				if hasDirty, err := hasUnsyncedDependents(tx, scope, d.Id); err != nil {
					return err
				} else if hasDirty {
					result.Skipped++
					continue
				}
				if _, err := tx.Exec("DELETE FROM "+scope+" WHERE id = ?", d.Id); err != nil {
					result.Skipped++
					continue
				}
				result.Applied = true
			}
			if _, err := tx.Exec(
				`INSERT INTO tomb (id, mtime, table_name, synced) VALUES (?, ?, ?, 1)
				 ON CONFLICT(id) DO UPDATE SET mtime = MAX(tomb.mtime, excluded.mtime), table_name = excluded.table_name, synced = 1`,
				d.Id, d.Mtime, scope,
			); err != nil {
				return err
			}
			if err := deleteBaseline(tx, accountID, scope, d.Id); err != nil {
				return err
			}
			if err := clearConflict(tx, accountID, scope, d.Id); err != nil {
				return err
			}
		}
	}
	return nil
}

func removeHiddenRow(tx *sqlx.Tx, accountID, scope, id string, synced bool, result *ApplyResult) error {
	if !synced {
		// Retain protected local edits for recovery/Pending Changes; hidden by replica_visibility.
		result.Skipped++
		return nil
	}
	if hasDirty, err := hasUnsyncedDependents(tx, scope, id); err != nil {
		return err
	} else if hasDirty {
		result.Skipped++
		return nil
	}
	// Record whether an unsynced local tomb existed prior to delete so trigger cleanup never erases it.
	var hadUnsyncedTomb bool
	var tombSynced bool
	if err := tx.Get(&tombSynced, "SELECT synced FROM tomb WHERE id = ? AND table_name = ?", id, scope); err == nil && !tombSynced {
		hadUnsyncedTomb = true
	}
	var cascadedTagID string
	var cascadedTagHadUnsyncedTomb bool
	if scope == "asset_checkpoint_tag" {
		cascadedTagID, cascadedTagHadUnsyncedTomb = inspectCheckpointTagCascade(tx, id)
	}
	if _, err := tx.Exec("DELETE FROM "+scope+" WHERE id = ?", id); err != nil {
		result.Skipped++
		return nil
	}
	if !hadUnsyncedTomb {
		if _, err := tx.Exec("DELETE FROM tomb WHERE id = ? AND table_name = ?", id, scope); err != nil {
			return err
		}
	}
	if cascadedTagID != "" && !cascadedTagHadUnsyncedTomb {
		if _, err := tx.Exec("DELETE FROM tomb WHERE id = ? AND table_name = 'asset_tag'", cascadedTagID); err != nil {
			return err
		}
	}
	if err := deleteBaseline(tx, accountID, scope, id); err != nil {
		return err
	}
	result.Applied = true
	return nil
}

func applyVisibilityReconciliation(
	ctx context.Context,
	tx *sqlx.Tx,
	accountID string,
	completeScopes map[string]bool,
	visibleByScope map[string]map[string]bool,
	result *ApplyResult,
) error {
	for i := len(syncTables) - 1; i >= 0; i-- {
		scope := syncTables[i].name
		if !completeScopes[scope] {
			continue
		}
		visible := visibleByScope[scope]
		if _, err := tx.Exec("DELETE FROM replica_visibility WHERE account_id = ? AND scope = ?", accountID, scope); err != nil {
			return err
		}
		for id := range visible {
			if _, err := tx.Exec(
				"INSERT OR IGNORE INTO replica_visibility (account_id, scope, entity_id) VALUES (?, ?, ?)",
				accountID, scope, id,
			); err != nil {
				return err
			}
		}

		localRows := []struct {
			ID     string `db:"id"`
			Synced bool   `db:"synced"`
		}{}
		if err := tx.Select(&localRows, "SELECT id, synced FROM "+scope); err != nil {
			return err
		}
		for _, row := range localRows {
			if err := ctx.Err(); err != nil {
				return err
			}
			if visible[row.ID] {
				continue
			}
			if err := removeHiddenRow(tx, accountID, scope, row.ID, row.Synced, result); err != nil {
				return err
			}
		}
	}
	return nil
}

func applySnapshotSettings(tx *sqlx.Tx, accountID string, settings []*pb.ReplicaSetting, result *ApplyResult) error {
	for _, s := range settings {
		if s == nil || localOnlyConfigs[s.Key] {
			continue
		}
		var localVal string
		var localSynced bool
		err := tx.QueryRow("SELECT value, synced FROM config WHERE name = ?", s.Key).Scan(&localVal, &localSynced)
		localExists := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		baseBlob, hasBase, berr := loadBaseline(tx, accountID, "config", s.Key)
		if berr != nil {
			return berr
		}
		remoteVal := s.Value
		if localExists && !localSynced {
			if remoteVal != nil && localVal == string(remoteVal) {
				if _, err := tx.Exec("UPDATE config SET synced = 1 WHERE name = ?", s.Key); err != nil {
					return err
				}
				if err := saveBaseline(tx, accountID, "config", s.Key, remoteVal, settingMtime(s)); err != nil {
					return err
				}
				if err := clearConflict(tx, accountID, "config", s.Key); err != nil {
					return err
				}
				result.Applied = true
				continue
			}
			if hasBase && bytes.Equal(baseBlob, remoteVal) {
				result.Skipped++
				continue
			}
			if err := recordConflict(tx, accountID, "config", s.Key, baseBlob, remoteVal, remoteVal == nil); err != nil {
				return err
			}
			result.Conflicts++
			result.Skipped++
			continue
		}
		if remoteVal == nil {
			if localExists {
				if _, err := tx.Exec("DELETE FROM config WHERE name = ?", s.Key); err != nil {
					return err
				}
				result.Applied = true
			}
			if err := deleteBaseline(tx, accountID, "config", s.Key); err != nil {
				return err
			}
			if err := clearConflict(tx, accountID, "config", s.Key); err != nil {
				return err
			}
			continue
		}
		if localExists && localVal == string(remoteVal) {
			if !hasBase || !bytes.Equal(baseBlob, remoteVal) {
				if err := saveBaseline(tx, accountID, "config", s.Key, remoteVal, settingMtime(s)); err != nil {
					return err
				}
			}
			if err := clearConflict(tx, accountID, "config", s.Key); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(
			`INSERT INTO config (name, value, mtime, synced) VALUES (?, ?, ?, 1)
			 ON CONFLICT(name) DO UPDATE SET value = excluded.value, mtime = excluded.mtime, synced = 1`,
			s.Key, string(remoteVal), settingMtime(s),
		); err != nil {
			return err
		}
		if err := saveBaseline(tx, accountID, "config", s.Key, remoteVal, settingMtime(s)); err != nil {
			return err
		}
		if err := clearConflict(tx, accountID, "config", s.Key); err != nil {
			return err
		}
		result.Applied = true
	}
	return nil
}

func settingMtime(s *pb.ReplicaSetting) int64 {
	if s.Mtime != nil {
		return *s.Mtime
	}
	return 0
}

func hasUnsyncedDependents(tx *sqlx.Tx, scope, id string) (bool, error) {
	var q string
	var args []any
	switch scope {
	case "collection":
		q = `WITH RECURSIVE subtree(cid) AS (
			SELECT ?
			UNION
			SELECT c.id FROM collection c JOIN subtree s ON c.parent_id = s.cid
		)
		SELECT EXISTS (SELECT 1 FROM collection WHERE id IN (SELECT cid FROM subtree) AND id != ? AND synced = 0)
			OR EXISTS (SELECT 1 FROM asset WHERE collection_id IN (SELECT cid FROM subtree) AND synced = 0)
			OR EXISTS (SELECT 1 FROM collection_assignee WHERE collection_id IN (SELECT cid FROM subtree) AND synced = 0)
			OR EXISTS (SELECT 1 FROM collection_dependency WHERE dependency_id IN (SELECT cid FROM subtree) AND synced = 0)
			OR EXISTS (SELECT 1 FROM integration_collection_mapping WHERE collection_id IN (SELECT cid FROM subtree) AND synced = 0)`
		args = []any{id, id}
	case "asset":
		q = `SELECT EXISTS (SELECT 1 FROM asset_checkpoint WHERE asset_id = ? AND synced = 0)
			OR EXISTS (SELECT 1 FROM asset_dependency WHERE (asset_id = ? OR dependency_id = ?) AND synced = 0)
			OR EXISTS (SELECT 1 FROM collection_dependency WHERE asset_id = ? AND synced = 0)
			OR EXISTS (SELECT 1 FROM asset_tag WHERE asset_id = ? AND synced = 0)
			OR EXISTS (SELECT 1 FROM asset_checkpoint_tag WHERE asset_id = ? AND synced = 0)
			OR EXISTS (SELECT 1 FROM integration_asset_mapping WHERE asset_id = ? AND synced = 0)`
		args = []any{id, id, id, id, id, id, id}
	case "asset_checkpoint":
		q = `SELECT EXISTS (SELECT 1 FROM asset_checkpoint WHERE source_checkpoint_id = ? AND synced = 0)
			OR EXISTS (SELECT 1 FROM asset_dependency WHERE checkpoint_id = ? AND synced = 0)
			OR EXISTS (SELECT 1 FROM asset_checkpoint_tag WHERE checkpoint_id = ? AND synced = 0)`
		args = []any{id, id, id}
	case "asset_checkpoint_tag":
		q = `SELECT EXISTS (SELECT 1 FROM asset_dependency WHERE asset_checkpoint_tag_id = ? AND synced = 0)
			OR EXISTS (
				SELECT 1 FROM asset_checkpoint_tag act
				JOIN asset_tag at ON at.asset_id = act.asset_id AND at.tag_id = act.tag_id
				WHERE act.id = ? AND at.synced = 0
			)`
		args = []any{id, id}
	case "tag":
		q = `SELECT EXISTS (SELECT 1 FROM asset_tag WHERE tag_id = ? AND synced = 0)
			OR EXISTS (SELECT 1 FROM asset_checkpoint_tag WHERE tag_id = ? AND synced = 0)`
		args = []any{id, id}
	case "role":
		q = `SELECT EXISTS (SELECT 1 FROM user WHERE role_id = ? AND synced = 0)`
		args = []any{id}
	case "user":
		q = `SELECT EXISTS (SELECT 1 FROM asset WHERE assignee_id = ? AND synced = 0)
			OR EXISTS (SELECT 1 FROM collection_assignee WHERE assignee_id = ? AND synced = 0)
			OR EXISTS (SELECT 1 FROM asset_checkpoint WHERE author_id = ? AND synced = 0)`
		args = []any{id, id, id}
	case "status":
		q = `SELECT EXISTS (SELECT 1 FROM asset WHERE status_id = ? AND synced = 0)`
		args = []any{id}
	case "asset_type":
		q = `SELECT EXISTS (SELECT 1 FROM asset WHERE asset_type_id = ? AND synced = 0)`
		args = []any{id}
	case "collection_type":
		q = `SELECT EXISTS (SELECT 1 FROM collection WHERE collection_type_id = ? AND synced = 0)`
		args = []any{id}
	case "dependency_type":
		q = `SELECT EXISTS (SELECT 1 FROM asset_dependency WHERE dependency_type_id = ? AND synced = 0)
			OR EXISTS (SELECT 1 FROM collection_dependency WHERE dependency_type_id = ? AND synced = 0)`
		args = []any{id, id}
	case "workflow":
		q = `SELECT EXISTS (SELECT 1 FROM workflow_collection WHERE workflow_id = ? AND synced = 0)
			OR EXISTS (SELECT 1 FROM workflow_asset WHERE workflow_id = ? AND synced = 0)
			OR EXISTS (SELECT 1 FROM workflow_link WHERE (workflow_id = ? OR linked_workflow_id = ?) AND synced = 0)`
		args = []any{id, id, id, id}
	default:
		return false, nil
	}
	var exists bool
	if err := tx.Get(&exists, q, args...); err != nil {
		return false, err
	}
	return exists, nil
}

func inspectCheckpointTagCascade(tx *sqlx.Tx, checkpointTagID string) (tagID string, hadUnsyncedTomb bool) {
	err := tx.Get(&tagID, `
		SELECT at.id FROM asset_checkpoint_tag act
		JOIN asset_tag at ON at.asset_id = act.asset_id AND at.tag_id = act.tag_id
		WHERE act.id = ?
	`, checkpointTagID)
	if err != nil || tagID == "" {
		return "", false
	}
	var tombSynced bool
	if err := tx.Get(&tombSynced, "SELECT synced FROM tomb WHERE id = ? AND table_name = 'asset_tag'", tagID); err == nil && !tombSynced {
		return tagID, true
	}
	return tagID, false
}

func hasDeferredParent(scope string, item protoreflect.Message, deferred map[string]map[string]bool) bool {
	if len(deferred) == 0 {
		return false
	}
	fieldStr := func(name string) string {
		f := item.Descriptor().Fields().ByName(protoreflect.Name(name))
		if f == nil {
			return ""
		}
		return item.Get(f).String()
	}
	isDef := func(s, id string) bool {
		return id != "" && deferred[s][id]
	}
	switch scope {
	case "collection":
		return isDef("collection", fieldStr("parent_id"))
	case "collection_assignee":
		return isDef("collection", fieldStr("collection_id")) || isDef("user", fieldStr("assignee_id"))
	case "asset":
		return isDef("collection", fieldStr("collection_id"))
	case "asset_checkpoint":
		return isDef("asset", fieldStr("asset_id")) || isDef("asset_checkpoint", fieldStr("source_checkpoint_id"))
	case "asset_tag":
		return isDef("asset", fieldStr("asset_id")) || isDef("tag", fieldStr("tag_id"))
	case "asset_checkpoint_tag":
		return isDef("asset", fieldStr("asset_id")) || isDef("tag", fieldStr("tag_id")) || isDef("asset_checkpoint", fieldStr("checkpoint_id"))
	case "asset_dependency":
		return isDef("asset", fieldStr("asset_id")) || isDef("asset", fieldStr("dependency_id")) || isDef("asset_checkpoint", fieldStr("checkpoint_id")) || isDef("asset_checkpoint_tag", fieldStr("asset_checkpoint_tag_id"))
	case "collection_dependency":
		return isDef("asset", fieldStr("asset_id")) || isDef("collection", fieldStr("dependency_id"))
	case "integration_collection_mapping":
		return isDef("integration_project", fieldStr("integration_project_id")) || isDef("collection", fieldStr("collection_id"))
	case "integration_asset_mapping":
		return isDef("integration_project", fieldStr("integration_project_id")) || isDef("asset", fieldStr("asset_id"))
	default:
		return false
	}
}

func sortCheckpointsBySource(items []protoreflect.Message) []protoreflect.Message {
	byID := make(map[string]protoreflect.Message, len(items))
	sourceOf := make(map[string]string, len(items))
	for _, item := range items {
		desc := item.Descriptor()
		id := item.Get(desc.Fields().ByName("id")).String()
		byID[id] = item
		if f := desc.Fields().ByName("source_checkpoint_id"); f != nil {
			sourceOf[id] = item.Get(f).String()
		}
	}
	visited := make(map[string]bool, len(items))
	out := make([]protoreflect.Message, 0, len(items))
	var visit func(id string)
	visit = func(id string) {
		if visited[id] {
			return
		}
		visited[id] = true
		if srcID := sourceOf[id]; srcID != "" {
			if _, ok := byID[srcID]; ok {
				visit(srcID)
			}
		}
		if item, ok := byID[id]; ok {
			out = append(out, item)
		}
	}
	for _, item := range items {
		visit(item.Get(item.Descriptor().Fields().ByName("id")).String())
	}
	return out
}

func loadBaseline(tx *sqlx.Tx, accountID, scope, id string) ([]byte, bool, error) {
	var blob []byte
	err := tx.QueryRow("SELECT canonical_blob FROM replica_baseline WHERE account_id = ? AND scope = ? AND entity_id = ?", accountID, scope, id).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return blob, true, nil
}

func saveBaseline(tx *sqlx.Tx, accountID, scope, id string, blob []byte, mtime int64) error {
	_, err := tx.Exec(`
		INSERT INTO replica_baseline (account_id, scope, entity_id, canonical_blob, canonical_mtime)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(account_id, scope, entity_id) DO UPDATE SET
			canonical_blob = excluded.canonical_blob,
			canonical_mtime = excluded.canonical_mtime
	`, accountID, scope, id, blob, mtime)
	return err
}

func deleteBaseline(tx *sqlx.Tx, accountID, scope, id string) error {
	_, err := tx.Exec("DELETE FROM replica_baseline WHERE account_id = ? AND scope = ? AND entity_id = ?", accountID, scope, id)
	return err
}

func loadConflict(tx *sqlx.Tx, accountID, scope, id string) (baseBlob, remoteBlob []byte, remoteDeleted, found bool, err error) {
	err = tx.QueryRow(
		"SELECT base_blob, remote_blob, remote_deleted FROM replica_conflict WHERE account_id = ? AND scope = ? AND entity_id = ?",
		accountID, scope, id,
	).Scan(&baseBlob, &remoteBlob, &remoteDeleted)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, false, false, nil
	}
	if err != nil {
		return nil, nil, false, false, err
	}
	return baseBlob, remoteBlob, remoteDeleted, true, nil
}

func recordConflict(tx *sqlx.Tx, accountID, scope, id string, baseBlob, remoteBlob []byte, remoteDeleted bool) error {
	// Preserve original common base once per key on replay.
	_, err := tx.Exec(`
		INSERT INTO replica_conflict (account_id, scope, entity_id, base_blob, remote_blob, remote_deleted, recorded_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id, scope, entity_id) DO UPDATE SET
			remote_blob = excluded.remote_blob,
			remote_deleted = excluded.remote_deleted,
			recorded_at = excluded.recorded_at
	`, accountID, scope, id, baseBlob, remoteBlob, boolInt(remoteDeleted), utils.GetEpochTime())
	return err
}

func clearConflict(tx *sqlx.Tx, accountID, scope, id string) error {
	_, err := tx.Exec("DELETE FROM replica_conflict WHERE account_id = ? AND scope = ? AND entity_id = ?", accountID, scope, id)
	return err
}

func sortCollectionsByDepth(items []protoreflect.Message) []protoreflect.Message {
	byID := make(map[string]protoreflect.Message, len(items))
	parentOf := make(map[string]string, len(items))
	for _, item := range items {
		desc := item.Descriptor()
		id := item.Get(desc.Fields().ByName("id")).String()
		byID[id] = item
		parentOf[id] = item.Get(desc.Fields().ByName("parent_id")).String()
	}
	visited := make(map[string]bool, len(items))
	out := make([]protoreflect.Message, 0, len(items))
	var visit func(id string)
	visit = func(id string) {
		if visited[id] {
			return
		}
		visited[id] = true
		if parentID := parentOf[id]; parentID != "" {
			if _, ok := byID[parentID]; ok {
				visit(parentID)
			}
		}
		if item, ok := byID[id]; ok {
			out = append(out, item)
		}
	}
	for _, item := range items {
		visit(item.Get(item.Descriptor().Fields().ByName("id")).String())
	}
	return out
}

func fieldSQLValue(scope string, row protoreflect.Message, col colSpec) any {
	val := row.Get(col.field)
	if col.field.HasOptionalKeyword() && !row.Has(col.field) {
		return nil
	}
	if col.field.Kind() == protoreflect.StringKind && val.String() == "" {
		if scope == "asset_dependency" && (col.name == "checkpoint_id" || col.name == "asset_checkpoint_tag_id") {
			return nil
		}
		if scope == "asset_checkpoint" && col.name == "source_checkpoint_id" {
			return nil
		}
	}
	switch col.field.Kind() {
	case protoreflect.BytesKind:
		return val.Bytes()
	case protoreflect.StringKind:
		return val.String()
	case protoreflect.Int64Kind:
		return val.Int()
	case protoreflect.BoolKind:
		if val.Bool() {
			return 1
		}
		return 0
	default:
		return val.Interface()
	}
}

func pbCollectionToModel(m protoreflect.Message) models.Collection {
	c, ok := m.Interface().(*pb.Collection)
	if !ok || c == nil {
		return models.Collection{}
	}
	return models.Collection{Id: c.Id, Name: c.Name, ParentId: c.ParentId, MTime: int(c.Mtime)}
}

func pbAssetToModel(m protoreflect.Message) models.Asset {
	a, ok := m.Interface().(*pb.Asset)
	if !ok || a == nil {
		return models.Asset{}
	}
	return models.Asset{Id: a.Id, Name: a.Name, Extension: a.Extension, CollectionId: a.CollectionId, MTime: int(a.Mtime)}
}

func isDeferrableConstraintError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "FOREIGN KEY constraint failed")
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func normalizeBlobForCompare(t tableSpec, blob []byte) ([]byte, error) {
	msg, err := unmarshalRowForScope(t, blob)
	if err != nil {
		return nil, err
	}
	fields := msg.Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		f := fields.Get(i)
		col := columnName(t.name, string(f.Name()))
		if col == "" || ignoredDiffFields[col] {
			msg.Clear(f)
		}
	}
	return proto.MarshalOptions{Deterministic: true}.Marshal(msg.Interface())
}

func rowsSemanticallyEqual(t tableSpec, blobA, blobB []byte) bool {
	if bytes.Equal(blobA, blobB) {
		return true
	}
	normA, err := normalizeBlobForCompare(t, blobA)
	if err != nil {
		return false
	}
	normB, err := normalizeBlobForCompare(t, blobB)
	if err != nil {
		return false
	}
	return bytes.Equal(normA, normB)
}
