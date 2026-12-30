package update

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"clustta/internal/auth_service"
	"clustta/internal/constants"
	"clustta/internal/projecthttp"
	"clustta/internal/repository"
	pb "clustta/internal/repository/repositorypb"
	"clustta/internal/repository/sync_service"
	"clustta/internal/settings"
	"clustta/internal/utils"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	kzstd "github.com/klauspost/compress/zstd"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func init() {
	sync_service.PublishRemoteMetadataHook = publishRemoteMetadata
}

func publishRemoteMetadata(
	ctx context.Context,
	dbConn *sqlx.DB,
	projectPath, remoteURL, userID string,
	data sync_service.ProjectData,
) (bool, error) {
	if !projecthttp.SupportsReplicaSync(remoteURL) {
		return false, nil
	}
	if enabled, err := settings.GetUseUpdateSync(); err != nil || !enabled {
		return false, nil
	}
	rtx, err := dbConn.Beginx()
	if err != nil {
		return true, err
	}
	projectID, err := utils.GetProjectId(rtx)
	if err != nil {
		_ = rtx.Rollback()
		return true, err
	}
	expectedToken, err := utils.GetProjectSyncToken(rtx)
	if err != nil {
		_ = rtx.Rollback()
		return true, err
	}
	state, _, err := LoadReplicaState(rtx, userID, projectID)
	if err != nil {
		_ = rtx.Rollback()
		return true, err
	}
	if state.AccessRevoked {
		_ = rtx.Rollback()
		return true, ErrAccessRevoked
	}
	pending, err := LoadPendingPublishes(rtx, userID, projectID)
	if err != nil {
		_ = rtx.Rollback()
		return true, err
	}
	conflicts, err := loadConflictKeys(rtx, userID)
	if err != nil {
		_ = rtx.Rollback()
		return true, err
	}
	_ = rtx.Rollback()

	// Retry persisted uncertain operations before submitting a new one.
	refreshed := false
	for _, p := range pending {
		var prevReq pb.ReplicaPublishRequest
		if err := proto.Unmarshal(p.IntentBlob, &prevReq); err != nil || prevReq.ProjectId == "" || prevReq.OperationId == "" || prevReq.ExpectedSyncToken == "" {
			deletePendingPublish(dbConn, userID, p.OperationID)
			continue
		}
		receipt, sendErr := SendPublish(ctx, remoteURL, &prevReq)
		if errors.Is(sendErr, ErrUnsupportedRoute) {
			return false, nil
		}
		if sendErr != nil {
			if errors.Is(sendErr, ErrRevisionConflict) {
				deletePendingPublish(dbConn, userID, p.OperationID)
				_, _ = UpdateProjectWithResult(ctx, projectPath, remoteURL, userID)
				refreshed = true
				continue
			}
			if isDefinitivePublishRejection(sendErr) {
				deletePendingPublish(dbConn, userID, p.OperationID)
			}
			return true, sendErr
		}
		needsSnap, recErr := commitReconcileReceipt(ctx, dbConn, userID, &prevReq, receipt)
		if recErr != nil {
			return true, recErr
		}
		if needsSnap {
			_, _ = UpdateProjectWithResult(ctx, projectPath, remoteURL, userID)
		}
		return true, nil
	}

	if refreshed {
		reloadedToken, reloadedConflicts, reloadErr := loadExpectedTokenAndConflicts(dbConn, userID)
		if reloadErr != nil {
			return true, reloadErr
		}
		expectedToken = reloadedToken
		conflicts = reloadedConflicts
	}

	for attempt := 0; attempt <= maxRevisionConflictRetries; attempt++ {
		if expectedToken == "" {
			res, updErr := UpdateProjectWithResult(ctx, projectPath, remoteURL, userID)
			if updErr != nil || res.SyncToken == "" {
				return false, nil
			}
			expectedToken = res.SyncToken
		}

		req := BuildPublishRequest(nil, projectID, expectedToken, data)
		stripConflictedRows(req, conflicts)
		if isEmptyPublishRequest(req) {
			return true, nil
		}

		ptx, err := dbConn.Beginx()
		if err != nil {
			return true, err
		}
		if err := RecordPendingPublish(ptx, userID, req); err != nil {
			_ = ptx.Rollback()
			return true, err
		}
		if err := ptx.Commit(); err != nil {
			return true, err
		}

		receipt, sendErr := SendPublish(ctx, remoteURL, req)
		if errors.Is(sendErr, ErrUnsupportedRoute) {
			deletePendingPublish(dbConn, userID, req.OperationId)
			return false, nil
		}
		if sendErr != nil {
			if errors.Is(sendErr, ErrRevisionConflict) {
				deletePendingPublish(dbConn, userID, req.OperationId)
				res, updErr := UpdateProjectWithResult(ctx, projectPath, remoteURL, userID)
				if attempt < maxRevisionConflictRetries && updErr == nil && res.SyncToken != "" && res.SyncToken != expectedToken {
					if reloadedToken, reloadedConflicts, reloadErr := loadExpectedTokenAndConflicts(dbConn, userID); reloadErr == nil {
						expectedToken = reloadedToken
						conflicts = reloadedConflicts
					} else {
						expectedToken = res.SyncToken
					}
					continue
				}
				return true, sendErr
			}
			if isDefinitivePublishRejection(sendErr) {
				deletePendingPublish(dbConn, userID, req.OperationId)
			}
			return true, sendErr
		}
		needsSnap, recErr := commitReconcileReceipt(ctx, dbConn, userID, req, receipt)
		if recErr != nil {
			return true, recErr
		}
		if needsSnap {
			_, _ = UpdateProjectWithResult(ctx, projectPath, remoteURL, userID)
		}
		return true, nil
	}
	return true, ErrRevisionConflict
}

func deletePendingPublish(dbConn *sqlx.DB, accountID, operationID string) {
	if dtx, derr := dbConn.Beginx(); derr == nil {
		_, _ = dtx.Exec("DELETE FROM replica_pending_publish WHERE account_id = ? AND operation_id = ?", accountID, operationID)
		_ = dtx.Commit()
	}
}

func isDefinitivePublishRejection(err error) bool {
	if errors.Is(err, ErrRevisionConflict) ||
		errors.Is(err, ErrOperationConflict) ||
		errors.Is(err, ErrAccessRevoked) ||
		errors.Is(err, ErrProjectNotFound) {
		return true
	}
	var conflictErr *sync_service.SyncConflictError
	return errors.As(err, &conflictErr)
}

func loadExpectedTokenAndConflicts(dbConn *sqlx.DB, userID string) (string, map[string]bool, error) {
	rtx, err := dbConn.Beginx()
	if err != nil {
		return "", nil, err
	}
	defer rtx.Rollback()
	token, err := utils.GetProjectSyncToken(rtx)
	if err != nil {
		return "", nil, err
	}
	conflicts, err := loadConflictKeys(rtx, userID)
	if err != nil {
		return "", nil, err
	}
	return token, conflicts, nil
}

func commitReconcileReceipt(ctx context.Context, dbConn *sqlx.DB, userID string, req *pb.ReplicaPublishRequest, receipt *pb.ReplicaPublishReceipt) (bool, error) {
	tx, err := dbConn.Beginx()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	needsSnap, err := ReconcilePublishReceipt(ctx, tx, userID, req, receipt)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return needsSnap, nil
}

func loadConflictKeys(tx *sqlx.Tx, accountID string) (map[string]bool, error) {
	rows := []struct {
		Scope    string `db:"scope"`
		EntityID string `db:"entity_id"`
	}{}
	if err := tx.Select(&rows, "SELECT scope, entity_id FROM replica_conflict WHERE account_id = ?", accountID); err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, r := range rows {
		out[r.Scope+"/"+r.EntityID] = true
	}
	return out, nil
}

func stripConflictedRows(req *pb.ReplicaPublishRequest, conflicts map[string]bool) {
	if len(conflicts) == 0 || req == nil {
		return
	}
	if req.Rows != nil {
		msg := req.Rows.ProtoReflect()
		for _, t := range syncTables {
			field := msg.Descriptor().Fields().ByNumber(t.field)
			list := msg.Get(field).List()
			if list.Len() == 0 {
				continue
			}
			kept := []protoreflect.Value{}
			changed := false
			for i := 0; i < list.Len(); i++ {
				row := list.Get(i).Message()
				id := row.Get(row.Descriptor().Fields().ByName("id")).String()
				if conflicts[t.name+"/"+id] {
					changed = true
					continue
				}
				kept = append(kept, list.Get(i))
			}
			if changed {
				newList := msg.NewField(field).List()
				for _, v := range kept {
					newList.Append(v)
				}
				msg.Set(field, protoreflect.ValueOfList(newList))
			}
		}
	}
	if len(req.Deletions) > 0 {
		kept := make([]*pb.Tomb, 0, len(req.Deletions))
		for _, d := range req.Deletions {
			if !conflicts[d.TableName+"/"+d.Id] {
				kept = append(kept, d)
			}
		}
		req.Deletions = kept
	}
	if len(req.Settings) > 0 {
		kept := make([]*pb.ReplicaSetting, 0, len(req.Settings))
		for _, s := range req.Settings {
			if s != nil && !conflicts["config/"+s.Key] {
				kept = append(kept, s)
			}
		}
		req.Settings = kept
	}
}

func isEmptyPublishRequest(req *pb.ReplicaPublishRequest) bool {
	if req == nil {
		return true
	}
	if len(req.Deletions) > 0 || len(req.Settings) > 0 {
		return false
	}
	if req.Rows == nil {
		return true
	}
	msg := req.Rows.ProtoReflect()
	for _, t := range syncTables {
		if msg.Get(msg.Descriptor().Fields().ByNumber(t.field)).List().Len() > 0 {
			return false
		}
	}
	return true
}

const (
	publishTimeout             = 2 * time.Minute
	maxRevisionConflictRetries = 1
)

var (
	ErrRevisionConflict  = errors.New("revision_conflict")
	ErrOperationConflict = errors.New("operation_conflict")
)

type PendingPublish struct {
	AccountID         string `db:"account_id"`
	OperationID       string `db:"operation_id"`
	ProjectID         string `db:"project_id"`
	ExpectedSyncToken string `db:"expected_sync_token"`
	IntentBlob        []byte `db:"intent_blob"`
	CreatedAt         int64  `db:"created_at"`
}

// RecordPendingPublish persists the exact outgoing publish intent before network I/O
// so interrupted or lost-response operations can be safely retried.
func RecordPendingPublish(tx *sqlx.Tx, accountID string, req *pb.ReplicaPublishRequest) error {
	if req.OperationId == "" {
		req.OperationId = uuid.NewString()
	}
	blob, err := proto.Marshal(req)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`
		INSERT INTO replica_pending_publish (
			account_id, operation_id, project_id, expected_sync_token, intent_blob, created_at
		) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id, operation_id) DO NOTHING
	`, accountID, req.OperationId, req.ProjectId, req.ExpectedSyncToken, blob, utils.GetEpochTime())
	return err
}

func LoadPendingPublishes(tx *sqlx.Tx, accountID, projectID string) ([]PendingPublish, error) {
	items := []PendingPublish{}
	err := tx.Select(&items,
		"SELECT * FROM replica_pending_publish WHERE account_id = ? AND project_id = ? ORDER BY created_at",
		accountID, projectID,
	)
	return items, err
}

func SendPublish(ctx context.Context, remoteURL string, req *pb.ReplicaPublishRequest) (*pb.ReplicaPublishReceipt, error) {
	publishURL, err := PublishURL(remoteURL)
	if err != nil {
		return nil, err
	}
	wire, err := proto.Marshal(req)
	if err != nil {
		return nil, err
	}
	encoder, err := kzstd.NewWriter(nil, kzstd.WithEncoderLevel(kzstd.SpeedDefault))
	if err != nil {
		return nil, err
	}
	compressed := encoder.EncodeAll(wire, nil)
	encoder.Close()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, publishURL, bytes.NewReader(compressed))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/x-protobuf")
	httpReq.Header.Set("Content-Encoding", "zstd")
	httpReq.Header.Set("Clustta-Agent", constants.USER_AGENT)
	auth_service.AttachBearerToken(httpReq)

	client := &http.Client{Timeout: publishTimeout}
	resp, err := projecthttp.New(client).Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return nil, ErrUnauthorized
	case http.StatusForbidden:
		return nil, ErrAccessRevoked
	case http.StatusNotFound:
		return nil, ErrProjectNotFound
	case http.StatusMethodNotAllowed:
		return nil, ErrUnsupportedRoute
	case http.StatusConflict:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		text := string(body)
		if strings.Contains(text, "revision_conflict") {
			return nil, ErrRevisionConflict
		}
		if strings.Contains(text, "operation_conflict") {
			return nil, ErrOperationConflict
		}
		var result sync_service.WriteResult
		if json.Unmarshal(body, &result) == nil && len(result.Conflicts) > 0 {
			return nil, &sync_service.SyncConflictError{Conflicts: result.Conflicts}
		}
		return nil, ErrRevisionConflict
	case http.StatusOK:
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("publish failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	raw, err := readBoundedBody(resp.Body, MaxMetadataBytes)
	if err != nil {
		return nil, err
	}
	if resp.Header.Get("Content-Encoding") == "zstd" {
		raw, err = decompressZstd(raw, MaxMetadataBytes)
		if err != nil {
			return nil, err
		}
	}
	receipt := &pb.ReplicaPublishReceipt{}
	if err := proto.Unmarshal(raw, receipt); err != nil {
		return nil, err
	}
	return receipt, nil
}

// ReconcilePublishReceipt updates baselines and clears synced flags only for rows
// whose current local value still matches the submitted intent, preserving later edits.
func ReconcilePublishReceipt(
	ctx context.Context,
	tx *sqlx.Tx,
	accountID string,
	req *pb.ReplicaPublishRequest,
	receipt *pb.ReplicaPublishReceipt,
) (needsSnapshot bool, err error) {
	if receipt == nil || receipt.ProjectId != req.ProjectId || receipt.OperationId != req.OperationId {
		return true, fmt.Errorf("mismatched publish receipt")
	}

	submittedByKey := map[string][]byte{}
	if req.Rows != nil {
		src := req.Rows.ProtoReflect()
		for _, t := range syncTables {
			list := src.Get(src.Descriptor().Fields().ByNumber(t.field)).List()
			for i := 0; i < list.Len(); i++ {
				row := list.Get(i).Message()
				id := row.Get(row.Descriptor().Fields().ByName("id")).String()
				blob, merr := proto.MarshalOptions{Deterministic: true}.Marshal(row.Interface())
				if merr != nil {
					return false, merr
				}
				submittedByKey[t.name+"/"+id] = blob
			}
		}
	}

	if receipt.AcceptedRows != nil {
		acc := receipt.AcceptedRows.ProtoReflect()
		for _, t := range syncTables {
			list := acc.Get(acc.Descriptor().Fields().ByNumber(t.field)).List()
			for i := 0; i < list.Len(); i++ {
				row := list.Get(i).Message()
				id := row.Get(row.Descriptor().Fields().ByName("id")).String()
				accBlob, merr := proto.MarshalOptions{Deterministic: true}.Marshal(row.Interface())
				if merr != nil {
					return false, merr
				}
				mtime := int64(0)
				if f := row.Descriptor().Fields().ByName("mtime"); f != nil {
					mtime = row.Get(f).Int()
				}
				if err := saveBaseline(tx, accountID, t.name, id, accBlob, mtime); err != nil {
					return false, err
				}
				submittedBlob, ok := submittedByKey[t.name+"/"+id]
				if !ok {
					continue
				}
				currentBlob, exists, rerr := readCurrentRowBlob(ctx, tx, t, id)
				if rerr != nil {
					return false, rerr
				}
				if exists && bytes.Equal(currentBlob, submittedBlob) {
					if err := writeCanonicalRow(ctx, tx, t.name, row); err != nil {
						return false, err
					}
					if err := clearConflict(tx, accountID, t.name, id); err != nil {
						return false, err
					}
				}
			}
		}
	}

	for _, d := range receipt.AcceptedDeletions {
		if _, err := tx.Exec(
			"UPDATE tomb SET synced = 1, mtime = MAX(mtime, ?) WHERE id = ? AND table_name = ?",
			d.Mtime, d.Id, d.TableName,
		); err != nil {
			return false, err
		}
		if err := deleteBaseline(tx, accountID, d.TableName, d.Id); err != nil {
			return false, err
		}
	}

	for _, s := range receipt.AcceptedSettings {
		if s == nil || localOnlyConfigs[s.Key] {
			continue
		}
		if s.Value != nil {
			if _, err := tx.Exec("UPDATE config SET synced = 1 WHERE name = ? AND value = ?", s.Key, string(s.Value)); err != nil {
				return false, err
			}
			if err := saveBaseline(tx, accountID, "config", s.Key, s.Value, settingMtime(s)); err != nil {
				return false, err
			}
			if err := clearConflict(tx, accountID, "config", s.Key); err != nil {
				return false, err
			}
			continue
		}
		if err := deleteBaseline(tx, accountID, "config", s.Key); err != nil {
			return false, err
		}
		if err := clearConflict(tx, accountID, "config", s.Key); err != nil {
			return false, err
		}
	}

	if _, err := tx.Exec("DELETE FROM replica_pending_publish WHERE account_id = ? AND operation_id = ?", accountID, req.OperationId); err != nil {
		return false, err
	}

	localToken, err := utils.GetProjectSyncToken(tx)
	if err != nil {
		return false, err
	}
	if localToken != receipt.PreviousSyncToken {
		return true, nil
	}
	if err := utils.SetProjectSyncToken(tx, receipt.SyncToken); err != nil {
		return false, err
	}
	state, _, err := LoadReplicaState(tx, accountID, req.ProjectId)
	if err != nil {
		return false, err
	}
	now := utils.GetEpochTime()
	if _, err := tx.Exec(`
		INSERT INTO replica_state (account_id, project_id, applied_sync_token, replica_generation, has_deferred_updates, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id, project_id) DO UPDATE SET
			applied_sync_token = excluded.applied_sync_token,
			replica_generation = replica_state.replica_generation + 1,
			updated_at = excluded.updated_at
	`, accountID, req.ProjectId, receipt.SyncToken, state.ReplicaGeneration+1, boolInt(state.HasDeferredUpdates), now); err != nil {
		return false, err
	}
	return false, nil
}

func readCurrentRowBlob(ctx context.Context, tx *sqlx.Tx, t tableSpec, id string) ([]byte, bool, error) {
	msg := (&pb.ProjectData{}).ProtoReflect()
	field := msg.Descriptor().Fields().ByNumber(t.field)
	elem := msg.Mutable(field).List().NewElement().Message()
	cols := tableColumns(t.name, elem.Descriptor())
	names := make([]string, len(cols))
	dest := make([]any, len(cols))
	raws := make([][]byte, len(cols))
	for i, c := range cols {
		names[i] = "CAST(" + c.name + " AS BLOB)"
		dest[i] = &raws[i]
	}
	query := "SELECT " + strings.Join(names, ",") + " FROM " + t.name + " WHERE id = ?"
	err := tx.QueryRowContext(ctx, query, id).Scan(dest...)
	if err != nil {
		return nil, false, nil
	}
	for i, c := range cols {
		if raws[i] == nil {
			continue
		}
		if err := setProtoFieldFromBytes(elem, c, raws[i]); err != nil {
			return nil, false, err
		}
	}
	blob, err := proto.MarshalOptions{Deterministic: true}.Marshal(elem.Interface())
	if err != nil {
		return nil, false, err
	}
	return blob, true, nil
}

func setProtoFieldFromBytes(row protoreflect.Message, col colSpec, raw []byte) error {
	switch col.field.Kind() {
	case protoreflect.BytesKind:
		row.Set(col.field, protoreflect.ValueOfBytes(raw))
	case protoreflect.StringKind:
		row.Set(col.field, protoreflect.ValueOfString(string(raw)))
	case protoreflect.Int64Kind:
		var n int64
		if _, err := fmt.Sscanf(string(raw), "%d", &n); err != nil {
			return err
		}
		row.Set(col.field, protoreflect.ValueOfInt64(n))
	case protoreflect.BoolKind:
		s := string(raw)
		row.Set(col.field, protoreflect.ValueOfBool(s == "1" || strings.EqualFold(s, "true")))
	}
	return nil
}

// BuildPublishRequest collects current unsynced rows, settings, and deletions into an RFC 054 request.
func BuildPublishRequest(tx *sqlx.Tx, projectID, expectedToken string, data sync_service.ProjectData) *pb.ReplicaPublishRequest {
	settings := make([]*pb.ReplicaSetting, 0, len(data.ProjectConfigs)+1)
	for _, cfg := range data.ProjectConfigs {
		mtime := int64(cfg.Mtime)
		settings = append(settings, &pb.ReplicaSetting{
			Key:   cfg.Name,
			Value: []byte(cfg.Value),
			Mtime: &mtime,
		})
	}
	if data.ProjectPreview != "" {
		settings = append(settings, &pb.ReplicaSetting{
			Key:   "project_preview",
			Value: []byte(data.ProjectPreview),
		})
	}
	return &pb.ReplicaPublishRequest{
		ContractVersion:   ContractVersion,
		ProjectId:         projectID,
		OperationId:       uuid.NewString(),
		ExpectedSyncToken: expectedToken,
		Rows: &pb.ProjectData{
			ProjectPreview:                data.ProjectPreview,
			ProjectConfigs:                repository.ToPbProjectConfigs(data.ProjectConfigs),
			CollectionTypes:               repository.ToPbCollectionTypes(data.CollectionTypes),
			Collections:                   repository.ToPbCollections(data.Collections),
			CollectionAssignees:           repository.ToPbCollectionAssignees(data.CollectionAssignees),
			AssetTypes:                    repository.ToPbAssetTypes(data.AssetTypes),
			Assets:                        repository.ToPbAssets(data.Assets),
			AssetCheckpoints:              repository.ToPbCheckpoints(data.AssetCheckpoints),
			AssetDependencies:             repository.ToPbAssetDependencies(data.AssetDependencies),
			AssetCheckpointTags:           repository.ToPbAssetCheckpointTags(data.AssetCheckpointTags),
			CollectionDependencies:        repository.ToPbCollectionDependencies(data.CollectionDependencies),
			Statuses:                      repository.ToPbStatuses(data.Statuses),
			DependencyTypes:               repository.ToPbDependencyTypes(data.DependencyTypes),
			Users:                         repository.ToPbUsers(data.Users),
			Roles:                         repository.ToPbRoles(data.Roles),
			Templates:                     repository.ToPbTemplates(data.Templates),
			Workflows:                     repository.ToPbWorkflows(data.Workflows),
			WorkflowLinks:                 repository.ToPbWorkflowLinks(data.WorkflowLinks),
			WorkflowCollections:           repository.ToPbWorkflowCollections(data.WorkflowCollections),
			WorkflowAssets:                repository.ToPbWorkflowAssets(data.WorkflowAssets),
			Tags:                          repository.ToPbTags(data.Tags),
			AssetTags:                     repository.ToPbAssetTags(data.AssetTags),
			IntegrationProjects:           repository.ToPbIntegrationProjects(data.IntegrationProjects),
			IntegrationCollectionMappings: repository.ToPbIntegrationCollectionMappings(data.IntegrationCollectionMappings),
			IntegrationAssetMappings:      repository.ToPbIntegrationAssetMappings(data.IntegrationAssetMappings),
		},
		Deletions: repository.ToPbTombs(data.Tombs),
		Settings:  settings,
	}
}
