package update

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"clustta/internal/repository"

	"github.com/jmoiron/sqlx"
	"google.golang.org/protobuf/reflect/protoreflect"
)

var (
	ErrNoBaseline         = errors.New("no replica baseline available")
	ErrUnsyncedDependents = errors.New("cannot discard item while unsynced items depend on it")
)

var assetChildScopes = []struct {
	scope       string
	parentQuery string
}{
	{"asset_dependency", "SELECT id FROM asset_dependency WHERE asset_id = ? OR dependency_id = ?"},
	{"collection_dependency", "SELECT id FROM collection_dependency WHERE asset_id = ?"},
	{"asset_checkpoint_tag", "SELECT id FROM asset_checkpoint_tag WHERE asset_id = ?"},
	{"asset_tag", "SELECT id FROM asset_tag WHERE asset_id = ?"},
	{"asset_checkpoint", "SELECT id FROM asset_checkpoint WHERE asset_id = ?"},
}

// HasReplicaBaseline reports whether the account has a completed replica baseline for the project.
func HasReplicaBaseline(tx *sqlx.Tx, accountID, projectID string) (bool, error) {
	if projectID == "" {
		return false, nil
	}
	state, found, err := LoadReplicaState(tx, accountID, projectID)
	if err != nil {
		return false, err
	}
	return found && state.AppliedSyncToken != "", nil
}

// DiscardItemFromBaseline reverts a single entity or config key to its last-synced
// replica baseline, or deletes it if it was created locally without a baseline.
func DiscardItemFromBaseline(
	ctx context.Context,
	tx *sqlx.Tx,
	accountID, projectID, scope, entityID string,
) error {
	hasBaseline, err := HasReplicaBaseline(tx, accountID, projectID)
	if err != nil {
		return err
	}
	if !hasBaseline {
		return ErrNoBaseline
	}
	switch scope {
	case "config":
		return discardConfigFromBaseline(tx, accountID, entityID)
	case "asset":
		return discardAssetFromBaseline(ctx, tx, accountID, entityID)
	case "collection":
		return discardCollectionFromBaseline(ctx, tx, accountID, entityID)
	}
	t, ok := tableSpecByName(scope)
	if !ok {
		return fmt.Errorf("unsupported discard scope: %s", scope)
	}
	return restoreOrDeleteRowFromBaseline(ctx, tx, accountID, t, entityID, true)
}

func discardConfigFromBaseline(tx *sqlx.Tx, accountID, key string) error {
	if !slices.Contains(syncedConfigKeys, key) {
		return fmt.Errorf("unsupported config key: %s", key)
	}
	var blob []byte
	var mtime int64
	err := tx.QueryRow(
		"SELECT canonical_blob, canonical_mtime FROM replica_baseline WHERE account_id = ? AND scope = 'config' AND entity_id = ?",
		accountID, key,
	).Scan(&blob, &mtime)
	switch {
	case err == nil:
		if _, err := tx.Exec(
			`INSERT INTO config (name, value, mtime, synced) VALUES (?, ?, ?, 1)
			 ON CONFLICT(name) DO UPDATE SET value = excluded.value, mtime = excluded.mtime, synced = 1`,
			key, string(blob), mtime,
		); err != nil {
			return err
		}
	case errors.Is(err, sql.ErrNoRows):
		// Never delete a config row blindly without a baseline; fall back to the live server.
		return ErrNoBaseline
	default:
		return err
	}
	return clearConflict(tx, accountID, "config", key)
}

func restoreOrDeleteRowFromBaseline(
	ctx context.Context,
	tx *sqlx.Tx,
	accountID string,
	t tableSpec,
	entityID string,
	checkDeps bool,
) error {
	blob, found, err := loadBaseline(tx, accountID, t.name, entityID)
	if err != nil {
		return err
	}
	if found {
		row, err := unmarshalRowForScope(t, blob)
		if err != nil {
			return err
		}
		if err := writeCanonicalRow(ctx, tx, t.name, row); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM tomb WHERE id = ? AND table_name = ?", entityID, t.name); err != nil {
			return err
		}
		return clearConflict(tx, accountID, t.name, entityID)
	}
	if checkDeps {
		hasDirty, err := hasUnsyncedDependents(tx, t.name, entityID)
		if err != nil {
			return err
		}
		if hasDirty {
			return ErrUnsyncedDependents
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM "+t.name+" WHERE id = ?", entityID); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM tomb WHERE id = ? AND table_name = ?", entityID, t.name); err != nil {
		return err
	}
	return clearConflict(tx, accountID, t.name, entityID)
}

func discardAssetFromBaseline(ctx context.Context, tx *sqlx.Tx, accountID, assetID string) error {
	assetSpec, _ := tableSpecByName("asset")
	childIDs := make(map[string]map[string]bool, len(assetChildScopes))
	baselineRows := make(map[string][]protoreflect.Message, len(assetChildScopes))

	for _, child := range assetChildScopes {
		idSet := map[string]bool{}
		args := []any{assetID}
		if child.scope == "asset_dependency" {
			args = append(args, assetID)
		}
		localIDs := []string{}
		if err := tx.Select(&localIDs, child.parentQuery, args...); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		for _, id := range localIDs {
			idSet[id] = true
		}
		spec, _ := tableSpecByName(child.scope)
		rows, err := loadBaselineRowsMatching(tx, accountID, spec, func(msg protoreflect.Message) bool {
			return rowBelongsToAsset(child.scope, msg, assetID)
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			id := row.Get(row.Descriptor().Fields().ByName("id")).String()
			idSet[id] = true
		}
		childIDs[child.scope] = idSet
		baselineRows[child.scope] = rows
	}

	// Delete local children in FK-safe order before touching the asset row.
	for _, child := range assetChildScopes {
		args := []any{assetID}
		where := "asset_id = ?"
		if child.scope == "asset_dependency" {
			where = "asset_id = ? OR dependency_id = ?"
			args = append(args, assetID)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+child.scope+" WHERE "+where, args...); err != nil {
			return err
		}
	}

	if err := restoreOrDeleteRowFromBaseline(ctx, tx, accountID, assetSpec, assetID, false); err != nil {
		return err
	}

	// Restore baseline children in reverse (parent-before-child) order.
	restoreOrder := []string{"asset_checkpoint", "asset_tag", "asset_checkpoint_tag", "collection_dependency", "asset_dependency"}
	for _, scope := range restoreOrder {
		rows := baselineRows[scope]
		if scope == "asset_checkpoint" && len(rows) > 1 {
			rows = sortCheckpointsBySource(rows)
		}
		for _, row := range rows {
			if err := writeCanonicalRow(ctx, tx, scope, row); err != nil {
				return err
			}
		}
		for id := range childIDs[scope] {
			if _, err := tx.Exec("DELETE FROM tomb WHERE id = ? AND table_name = ?", id, scope); err != nil {
				return err
			}
			if err := clearConflict(tx, accountID, scope, id); err != nil {
				return err
			}
		}
	}
	return repository.ReconcilePendingPathUpdates(tx)
}

func discardCollectionFromBaseline(ctx context.Context, tx *sqlx.Tx, accountID, collectionID string) error {
	colSpec, _ := tableSpecByName("collection")
	assigneeSpec, _ := tableSpecByName("collection_assignee")

	idSet := map[string]bool{}
	localIDs := []string{}
	if err := tx.Select(&localIDs, "SELECT id FROM collection_assignee WHERE collection_id = ?", collectionID); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	for _, id := range localIDs {
		idSet[id] = true
	}
	baselineAssignees, err := loadBaselineRowsMatching(tx, accountID, assigneeSpec, func(msg protoreflect.Message) bool {
		return msgFieldString(msg, "collection_id") == collectionID
	})
	if err != nil {
		return err
	}
	for _, row := range baselineAssignees {
		idSet[msgFieldString(row, "id")] = true
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM collection_assignee WHERE collection_id = ?", collectionID); err != nil {
		return err
	}
	if err := restoreOrDeleteRowFromBaseline(ctx, tx, accountID, colSpec, collectionID, true); err != nil {
		return err
	}
	for _, row := range baselineAssignees {
		if err := writeCanonicalRow(ctx, tx, "collection_assignee", row); err != nil {
			return err
		}
	}
	for id := range idSet {
		if _, err := tx.Exec("DELETE FROM tomb WHERE id = ? AND table_name = 'collection_assignee'", id); err != nil {
			return err
		}
		if err := clearConflict(tx, accountID, "collection_assignee", id); err != nil {
			return err
		}
	}
	return repository.ReconcilePendingPathUpdates(tx)
}

func loadBaselineRowsMatching(
	tx *sqlx.Tx,
	accountID string,
	t tableSpec,
	match func(protoreflect.Message) bool,
) ([]protoreflect.Message, error) {
	blobs := [][]byte{}
	if err := tx.Select(
		&blobs,
		"SELECT canonical_blob FROM replica_baseline WHERE account_id = ? AND scope = ?",
		accountID, t.name,
	); err != nil {
		return nil, err
	}
	out := []protoreflect.Message{}
	for _, blob := range blobs {
		row, err := unmarshalRowForScope(t, blob)
		if err != nil {
			return nil, err
		}
		if match(row) {
			out = append(out, row)
		}
	}
	return out, nil
}

func rowBelongsToAsset(scope string, msg protoreflect.Message, assetID string) bool {
	if msgFieldString(msg, "asset_id") == assetID {
		return true
	}
	return scope == "asset_dependency" && msgFieldString(msg, "dependency_id") == assetID
}

func msgFieldString(msg protoreflect.Message, name string) string {
	f := msg.Descriptor().Fields().ByName(protoreflect.Name(name))
	if f == nil {
		return ""
	}
	return msg.Get(f).String()
}
