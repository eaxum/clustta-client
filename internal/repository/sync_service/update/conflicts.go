package update

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"clustta/internal/repository"
	"clustta/internal/repository/models"
	pb "clustta/internal/repository/repositorypb"
	"clustta/internal/utils"

	"github.com/jmoiron/sqlx"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	ResolutionKeepLocal = "keep_local"
	ResolutionUseRemote = "use_remote"
)

// ReplicaConflictField describes one differing field between local and remote values.
type ReplicaConflictField struct {
	Field       string `json:"field"`
	Label       string `json:"label"`
	LocalValue  string `json:"local_value"`
	RemoteValue string `json:"remote_value"`
}

// ReplicaConflictVersion summarizes one side (local or remote) of a conflicted item.
type ReplicaConflictVersion struct {
	Name            string `json:"name,omitempty"`
	Description     string `json:"description,omitempty"`
	StatusName      string `json:"status_name,omitempty"`
	StatusShortName string `json:"status_short_name,omitempty"`
	StatusColor     string `json:"status_color,omitempty"`
	AssigneeID      string `json:"assignee_id,omitempty"`
	AssigneeName    string `json:"assignee_name,omitempty"`
	TypeName        string `json:"type_name,omitempty"`
	TypeIcon        string `json:"type_icon,omitempty"`
	Extension       string `json:"extension,omitempty"`
	Value           string `json:"value,omitempty"`
	Deleted         bool   `json:"deleted,omitempty"`
}

// ReplicaConflictItem represents one persisted row conflict in replica_conflict.
type ReplicaConflictItem struct {
	Scope         string                  `json:"scope"`
	EntityID      string                  `json:"entity_id"`
	DisplayName   string                  `json:"display_name"`
	RemoteDeleted bool                    `json:"remote_deleted"`
	RecordedAt    int64                   `json:"recorded_at"`
	Fields        []ReplicaConflictField  `json:"fields"`
	Local         *ReplicaConflictVersion `json:"local,omitempty"`
	Remote        *ReplicaConflictVersion `json:"remote,omitempty"`
}

type rawConflictRow struct {
	Scope         string `db:"scope"`
	EntityID      string `db:"entity_id"`
	BaseBlob      []byte `db:"base_blob"`
	RemoteBlob    []byte `db:"remote_blob"`
	RemoteDeleted bool   `db:"remote_deleted"`
	RecordedAt    int64  `db:"recorded_at"`
}

var ignoredDiffFields = map[string]bool{
	"id":         true,
	"mtime":      true,
	"created_at": true,
	"synced":     true,
}

var configLabels = map[string]string{
	"project_name":            "Project Name",
	"project_icon":            "Project Icon",
	"is_closed":               "Archived State",
	"ignore_list":             "Ignore List",
	"project_preview":         "Project Preview",
	"project_script_settings": "Script Settings",
	"dcc_prelaunch_hooks":     "Prelaunch Hooks",
}

func tableSpecByName(scope string) (tableSpec, bool) {
	for _, t := range syncTables {
		if t.name == scope {
			return t, true
		}
	}
	return tableSpec{}, false
}

func unmarshalRowForScope(t tableSpec, blob []byte) (protoreflect.Message, error) {
	data := &pb.ProjectData{}
	msg := data.ProtoReflect()
	field := msg.Descriptor().Fields().ByNumber(t.field)
	elem := msg.Mutable(field).List().NewElement().Message()
	if len(blob) > 0 {
		if err := proto.Unmarshal(blob, elem.Interface()); err != nil {
			return nil, err
		}
	}
	return elem, nil
}

func friendlyFieldLabel(fieldName string) string {
	trimmed := strings.TrimSuffix(fieldName, "_id")
	parts := strings.Split(trimmed, "_")
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, " ")
}

func resolveRefDisplay(tx *sqlx.Tx, fieldName, raw string) string {
	if raw == "" {
		return "(none)"
	}
	var label string
	var err error
	switch fieldName {
	case "status_id":
		err = tx.Get(&label, "SELECT name FROM status WHERE id = ?", raw)
	case "assignee_id", "assigner_id", "author_id":
		err = tx.Get(&label, `SELECT COALESCE(NULLIF(TRIM(COALESCE(first_name, '') || ' ' || COALESCE(last_name, '')), ''), username, id) FROM user WHERE id = ?`, raw)
	case "collection_id", "parent_id":
		err = tx.Get(&label, "SELECT name FROM collection WHERE id = ?", raw)
	case "asset_type_id":
		err = tx.Get(&label, "SELECT name FROM asset_type WHERE id = ?", raw)
	case "collection_type_id":
		err = tx.Get(&label, "SELECT name FROM collection_type WHERE id = ?", raw)
	case "dependency_type_id":
		err = tx.Get(&label, "SELECT name FROM dependency_type WHERE id = ?", raw)
	case "tag_id":
		err = tx.Get(&label, "SELECT name FROM tag WHERE id = ?", raw)
	case "role_id":
		err = tx.Get(&label, "SELECT name FROM role WHERE id = ?", raw)
	default:
		return raw
	}
	if err != nil || label == "" {
		return raw
	}
	return label
}

func formatMessageField(tx *sqlx.Tx, msg protoreflect.Message, col colSpec) string {
	if msg == nil {
		return ""
	}
	val := msg.Get(col.field)
	switch col.field.Kind() {
	case protoreflect.StringKind:
		return resolveRefDisplay(tx, col.name, val.String())
	case protoreflect.BoolKind:
		if val.Bool() {
			return "Yes"
		}
		return "No"
	case protoreflect.Int64Kind:
		return fmt.Sprintf("%d", val.Int())
	case protoreflect.BytesKind:
		return string(val.Bytes())
	default:
		return fmt.Sprintf("%v", val.Interface())
	}
}

func stringFieldValue(msg protoreflect.Message, name string) string {
	f := msg.Descriptor().Fields().ByName(protoreflect.Name(name))
	if f == nil || f.Kind() != protoreflect.StringKind {
		return ""
	}
	return msg.Get(f).String()
}

func lookupNameAndMeta(tx *sqlx.Tx, query, id string) (name, meta string) {
	var row struct {
		Name string `db:"name"`
		Meta string `db:"meta"`
	}
	if err := tx.Get(&row, query, id); err != nil {
		return "", ""
	}
	return row.Name, row.Meta
}

func buildVersionSummary(tx *sqlx.Tx, msg protoreflect.Message) *ReplicaConflictVersion {
	if msg == nil {
		return nil
	}
	summary := &ReplicaConflictVersion{
		Name:        stringFieldValue(msg, "name"),
		Description: stringFieldValue(msg, "description"),
		Extension:   stringFieldValue(msg, "extension"),
	}
	if statusID := stringFieldValue(msg, "status_id"); statusID != "" {
		var statusRow struct {
			Name      string `db:"name"`
			ShortName string `db:"short_name"`
			Color     string `db:"color"`
		}
		if err := tx.Get(&statusRow, "SELECT name, COALESCE(short_name, '') AS short_name, COALESCE(color, '') AS color FROM status WHERE id = ?", statusID); err == nil {
			summary.StatusName = statusRow.Name
			summary.StatusShortName = statusRow.ShortName
			summary.StatusColor = statusRow.Color
		}
		if summary.StatusName == "" {
			summary.StatusName = statusID
		}
		if summary.StatusShortName == "" {
			summary.StatusShortName = summary.StatusName
		}
	}
	if assigneeID := stringFieldValue(msg, "assignee_id"); assigneeID != "" {
		summary.AssigneeID = assigneeID
		summary.AssigneeName = resolveRefDisplay(tx, "assignee_id", assigneeID)
	}
	if assetTypeID := stringFieldValue(msg, "asset_type_id"); assetTypeID != "" {
		name, icon := lookupNameAndMeta(tx, "SELECT name, COALESCE(icon, '') AS meta FROM asset_type WHERE id = ?", assetTypeID)
		summary.TypeName = name
		summary.TypeIcon = icon
	} else if colTypeID := stringFieldValue(msg, "collection_type_id"); colTypeID != "" {
		name, icon := lookupNameAndMeta(tx, "SELECT name, COALESCE(icon, '') AS meta FROM collection_type WHERE id = ?", colTypeID)
		summary.TypeName = name
		summary.TypeIcon = icon
	}
	return summary
}

func displayNameFromMessages(localMsg, remoteMsg protoreflect.Message, fallback string) string {
	for _, m := range []protoreflect.Message{localMsg, remoteMsg} {
		if m == nil {
			continue
		}
		if f := m.Descriptor().Fields().ByName("name"); f != nil {
			if name := m.Get(f).String(); name != "" {
				return name
			}
		}
	}
	return fallback
}

// ListConflicts returns human-readable diffs for unresolved conflicts of accountID.
func ListConflicts(ctx context.Context, tx *sqlx.Tx, accountID string) ([]ReplicaConflictItem, error) {
	rows := []rawConflictRow{}
	if err := tx.SelectContext(ctx, &rows, `
		SELECT scope, entity_id, base_blob, remote_blob, remote_deleted, recorded_at
		FROM replica_conflict
		WHERE account_id = ?
		ORDER BY recorded_at DESC, scope, entity_id
	`, accountID); err != nil {
		return nil, err
	}
	items := make([]ReplicaConflictItem, 0, len(rows))
	for _, row := range rows {
		item := ReplicaConflictItem{
			Scope:         row.Scope,
			EntityID:      row.EntityID,
			DisplayName:   row.EntityID,
			RemoteDeleted: row.RemoteDeleted,
			RecordedAt:    row.RecordedAt,
			Fields:        []ReplicaConflictField{},
		}
		if row.Scope == "config" {
			label := configLabels[row.EntityID]
			if label == "" {
				label = friendlyFieldLabel(row.EntityID)
			}
			item.DisplayName = label
			var localVal string
			if err := tx.Get(&localVal, "SELECT value FROM config WHERE name = ?", row.EntityID); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			remoteVal := string(row.RemoteBlob)
			if row.RemoteDeleted {
				remoteVal = "(removed)"
			}
			item.Local = &ReplicaConflictVersion{
				Name:  label,
				Value: localVal,
			}
			item.Remote = &ReplicaConflictVersion{
				Name:    label,
				Value:   remoteVal,
				Deleted: row.RemoteDeleted,
			}
			item.Fields = append(item.Fields, ReplicaConflictField{
				Field:       row.EntityID,
				Label:       label,
				LocalValue:  localVal,
				RemoteValue: remoteVal,
			})
			items = append(items, item)
			continue
		}

		t, ok := tableSpecByName(row.Scope)
		if !ok {
			items = append(items, item)
			continue
		}
		var remoteMsg protoreflect.Message
		if !row.RemoteDeleted && len(row.RemoteBlob) > 0 {
			parsed, err := unmarshalRowForScope(t, row.RemoteBlob)
			if err != nil {
				return nil, fmt.Errorf("decode remote %s/%s: %w", row.Scope, row.EntityID, err)
			}
			remoteMsg = parsed
		}
		var localMsg protoreflect.Message
		localBlob, exists, err := readCurrentRowBlob(ctx, tx, t, row.EntityID)
		if err != nil {
			return nil, fmt.Errorf("read local %s/%s: %w", row.Scope, row.EntityID, err)
		}
		if exists {
			parsed, err := unmarshalRowForScope(t, localBlob)
			if err != nil {
				return nil, fmt.Errorf("decode local %s/%s: %w", row.Scope, row.EntityID, err)
			}
			localMsg = parsed
		}
		item.DisplayName = displayNameFromMessages(localMsg, remoteMsg, row.EntityID)
		item.Local = buildVersionSummary(tx, localMsg)
		if row.RemoteDeleted {
			item.Remote = &ReplicaConflictVersion{
				Name:    item.DisplayName,
				Deleted: true,
			}
		} else {
			item.Remote = buildVersionSummary(tx, remoteMsg)
		}
		if !row.RemoteDeleted && remoteMsg != nil && localMsg != nil {
			cols := tableColumns(row.Scope, remoteMsg.Descriptor())
			for _, col := range cols {
				if ignoredDiffFields[col.name] {
					continue
				}
				localStr := formatMessageField(tx, localMsg, col)
				remoteStr := formatMessageField(tx, remoteMsg, col)
				if localStr == remoteStr {
					continue
				}
				item.Fields = append(item.Fields, ReplicaConflictField{
					Field:       col.name,
					Label:       friendlyFieldLabel(col.name),
					LocalValue:  localStr,
					RemoteValue: remoteStr,
				})
			}
		}
		items = append(items, item)
	}
	return items, nil
}

// ResolveConflict resolves one persisted replica conflict using keep_local or use_remote.
func ResolveConflict(
	ctx context.Context,
	tx *sqlx.Tx,
	accountID, projectID, scope, entityID, choice string,
) error {
	if choice != ResolutionKeepLocal && choice != ResolutionUseRemote {
		return fmt.Errorf("invalid conflict resolution choice: %s", choice)
	}
	_, remoteBlob, remoteDeleted, found, err := loadConflict(tx, accountID, scope, entityID)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("conflict not found for %s/%s", scope, entityID)
	}
	if err := applyConflictChoice(ctx, tx, accountID, scope, entityID, remoteBlob, remoteDeleted, choice); err != nil {
		return err
	}
	return refreshDeferredState(tx, accountID, projectID)
}

// ResolveAllConflicts resolves every persisted conflict for accountID in safe dependency order.
func ResolveAllConflicts(
	ctx context.Context,
	tx *sqlx.Tx,
	accountID, projectID, choice string,
) (int, error) {
	if choice != ResolutionKeepLocal && choice != ResolutionUseRemote {
		return 0, fmt.Errorf("invalid conflict resolution choice: %s", choice)
	}
	rows := []rawConflictRow{}
	if err := tx.SelectContext(ctx, &rows, `
		SELECT scope, entity_id, base_blob, remote_blob, remote_deleted, recorded_at
		FROM replica_conflict
		WHERE account_id = ?
	`, accountID); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	tableRank := make(map[string]int, len(syncTables))
	for i, t := range syncTables {
		tableRank[t.name] = i
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if choice == ResolutionUseRemote && a.RemoteDeleted != b.RemoteDeleted {
			return !a.RemoteDeleted
		}
		ra, rb := tableRank[a.Scope], tableRank[b.Scope]
		if choice == ResolutionUseRemote && a.RemoteDeleted {
			return ra > rb
		}
		return ra < rb
	})
	for _, row := range rows {
		if err := applyConflictChoice(ctx, tx, accountID, row.Scope, row.EntityID, row.RemoteBlob, row.RemoteDeleted, choice); err != nil {
			return 0, err
		}
	}
	if err := refreshDeferredState(tx, accountID, projectID); err != nil {
		return 0, err
	}
	return len(rows), nil
}

func applyConflictChoice(
	ctx context.Context,
	tx *sqlx.Tx,
	accountID, scope, entityID string,
	remoteBlob []byte,
	remoteDeleted bool,
	choice string,
) error {
	if choice == ResolutionKeepLocal {
		if remoteDeleted {
			if err := deleteBaseline(tx, accountID, scope, entityID); err != nil {
				return err
			}
		} else {
			remoteMtime := int64(0)
			if scope != "config" {
				if t, ok := tableSpecByName(scope); ok && len(remoteBlob) > 0 {
					if msg, err := unmarshalRowForScope(t, remoteBlob); err == nil {
						if f := msg.Descriptor().Fields().ByName("mtime"); f != nil {
							remoteMtime = msg.Get(f).Int()
						}
					}
				}
			}
			if err := saveBaseline(tx, accountID, scope, entityID, remoteBlob, remoteMtime); err != nil {
				return err
			}
		}
		return clearConflict(tx, accountID, scope, entityID)
	}

	if scope == "config" {
		if remoteDeleted {
			if _, err := tx.ExecContext(ctx, "DELETE FROM config WHERE name = ?", entityID); err != nil {
				return err
			}
			if err := deleteBaseline(tx, accountID, scope, entityID); err != nil {
				return err
			}
		} else {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO config (name, value, mtime, synced) VALUES (?, ?, ?, 1)
				ON CONFLICT(name) DO UPDATE SET value = excluded.value, mtime = excluded.mtime, synced = 1
			`, entityID, string(remoteBlob), utils.GetEpochTime()); err != nil {
				return err
			}
			if err := saveBaseline(tx, accountID, scope, entityID, remoteBlob, utils.GetEpochTime()); err != nil {
				return err
			}
		}
		return clearConflict(tx, accountID, scope, entityID)
	}

	t, ok := tableSpecByName(scope)
	if !ok {
		return fmt.Errorf("unsupported conflict scope: %s", scope)
	}
	if remoteDeleted {
		hasDirty, err := hasUnsyncedDependents(tx, scope, entityID)
		if err != nil {
			return err
		}
		if hasDirty {
			return fmt.Errorf("cannot delete %s/%s because it has unsynced dependent items", scope, entityID)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+scope+" WHERE id = ?", entityID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tomb (id, mtime, table_name, synced) VALUES (?, ?, ?, 1)
			ON CONFLICT(id) DO UPDATE SET mtime = MAX(tomb.mtime, excluded.mtime), table_name = excluded.table_name, synced = 1
		`, entityID, utils.GetEpochTime(), scope); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM replica_visibility WHERE account_id = ? AND scope = ? AND entity_id = ?", accountID, scope, entityID); err != nil {
			return err
		}
		if err := deleteBaseline(tx, accountID, scope, entityID); err != nil {
			return err
		}
		return clearConflict(tx, accountID, scope, entityID)
	}

	remoteMsg, err := unmarshalRowForScope(t, remoteBlob)
	if err != nil {
		return fmt.Errorf("decode remote %s/%s: %w", scope, entityID, err)
	}
	if err := writeCanonicalRow(ctx, tx, scope, remoteMsg); err != nil {
		return err
	}
	remoteMtime := int64(0)
	if f := remoteMsg.Descriptor().Fields().ByName("mtime"); f != nil {
		remoteMtime = remoteMsg.Get(f).Int()
	}
	if err := saveBaseline(tx, accountID, scope, entityID, remoteBlob, remoteMtime); err != nil {
		return err
	}
	if scope == "collection" {
		if err := repository.RecordPendingPathUpdates(tx, []models.Collection{pbCollectionToModel(remoteMsg)}, nil, false); err != nil {
			return err
		}
		if err := repository.ReconcilePendingPathUpdates(tx); err != nil {
			return err
		}
	} else if scope == "asset" {
		if err := repository.RecordPendingPathUpdates(tx, nil, []models.Asset{pbAssetToModel(remoteMsg)}, false); err != nil {
			return err
		}
		if err := repository.ReconcilePendingPathUpdates(tx); err != nil {
			return err
		}
	}
	return clearConflict(tx, accountID, scope, entityID)
}

func refreshDeferredState(tx *sqlx.Tx, accountID, projectID string) error {
	var remaining int
	if err := tx.Get(&remaining, "SELECT COUNT(*) FROM replica_conflict WHERE account_id = ?", accountID); err != nil {
		return err
	}
	hasDeferred := 0
	if remaining > 0 {
		hasDeferred = 1
	}
	_, err := tx.Exec(`
		UPDATE replica_state
		SET has_deferred_updates = ?, updated_at = ?
		WHERE account_id = ? AND project_id = ?
	`, hasDeferred, utils.GetEpochTime(), accountID, projectID)
	return err
}
