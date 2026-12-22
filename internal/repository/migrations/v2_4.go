package migrations

import (
	"clustta/internal/utils"
	"strings"

	"github.com/jmoiron/sqlx"
)

const replicaTablesSQL = `
CREATE TABLE IF NOT EXISTS replica_state (
    account_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    applied_sync_token TEXT NOT NULL DEFAULT '',
    applied_cursor TEXT NOT NULL DEFAULT '',
    replica_generation INTEGER NOT NULL DEFAULT 0,
    has_deferred_updates BOOLEAN NOT NULL DEFAULT 0,
    effective_role_json TEXT NOT NULL DEFAULT '',
    access_revoked BOOLEAN NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (account_id, project_id)
);

CREATE TABLE IF NOT EXISTS replica_baseline (
    account_id TEXT NOT NULL,
    scope TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    canonical_blob BLOB NOT NULL,
    canonical_mtime INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (account_id, scope, entity_id)
);

CREATE TABLE IF NOT EXISTS replica_visibility (
    account_id TEXT NOT NULL,
    scope TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    PRIMARY KEY (account_id, scope, entity_id)
);

CREATE TABLE IF NOT EXISTS replica_conflict (
    account_id TEXT NOT NULL,
    scope TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    base_blob BLOB,
    remote_blob BLOB,
    remote_deleted BOOLEAN NOT NULL DEFAULT 0,
    recorded_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (account_id, scope, entity_id)
);

CREATE TABLE IF NOT EXISTS replica_pending_publish (
    account_id TEXT NOT NULL,
    operation_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    expected_sync_token TEXT NOT NULL,
    intent_blob BLOB NOT NULL,
    created_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (account_id, operation_id)
);`

type syncUpdateTrigger struct {
	table   string
	trigger string
}

var syncUpdateTriggers = []syncUpdateTrigger{
	{"template", "template_update"},
	{"workflow", "workflow_update"},
	{"workflow_collection", "workflow_collection_update"},
	{"workflow_asset", "workflow_asset_update"},
	{"workflow_link", "workflow_link_update"},
	{"tag", "tag_update"},
	{"collection", "collection_update"},
	{"collection_assignee", "collection_assignee_update"},
	{"collection_type", "collection_type_update"},
	{"asset", "asset_update"},
	{"asset_type", "asset_type_update"},
	{"dependency_type", "dependency_type_update"},
	{"collection_dependency", "collection_dependency_update"},
	{"asset_dependency", "asset_dependency_update"},
	{"status", "status_update"},
	{"asset_tag", "asset_tag_update"},
	{"asset_checkpoint_tag", "asset_checkpoint_tag_sync_update"},
	{"asset_checkpoint", "asset_checkpoint_update"},
	{"role", "role_update"},
	{"user", "user_update"},
	{"integration_project", "integration_project_update"},
	{"integration_collection_mapping", "integration_collection_mapping_update"},
	{"integration_asset_mapping", "integration_asset_mapping_update"},
}

// MigrateV2_4 adds checkpoint version numbers, replica state tracking tables,
// and updates sync triggers to detect same-second local edits.
func MigrateV2_4(tx *sqlx.Tx, _ string) error {
	if err := utils.AddColumnIfNotExist(tx, "asset_checkpoint", "version_number", "INTEGER", "0", false); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		CREATE INDEX IF NOT EXISTS idx_asset_checkpoint_version ON asset_checkpoint(asset_id, version_number);
	`); err != nil {
		return err
	}

	// Backfill rows that have no number yet, per asset, ordered by normalized
	// creation time (epoch values, RFC3339/SQLite text, and numeric strings) with
	// the id as tiebreak. Numbering continues after the asset's existing
	// maximum, so a second run is a no-op.
	type checkpointRow struct {
		Id      string `db:"id"`
		AssetId string `db:"asset_id"`
	}
	rows := []checkpointRow{}
	err := tx.Select(&rows, `
		SELECT id, asset_id FROM asset_checkpoint
		WHERE version_number = 0
		ORDER BY asset_id,
			CASE
				WHEN typeof(created_at) IN ('integer', 'real') THEN CAST(created_at AS INTEGER)
				ELSE COALESCE(unixepoch(created_at), CAST(created_at AS INTEGER))
			END,
			id
	`)
	if err != nil {
		return err
	}

	nextByAsset := map[string]int64{}
	for _, row := range rows {
		next, ok := nextByAsset[row.AssetId]
		if !ok {
			var maxVersion int64
			if err := tx.Get(&maxVersion, `
				SELECT COALESCE(MAX(version_number), 0) FROM asset_checkpoint WHERE asset_id = ?
			`, row.AssetId); err != nil {
				return err
			}
			next = maxVersion + 1
		}
		if _, err := tx.Exec(`
			UPDATE asset_checkpoint SET version_number = ? WHERE id = ? AND version_number = 0
		`, next, row.Id); err != nil {
			return err
		}
		nextByAsset[row.AssetId] = next + 1
	}

	if _, err := tx.Exec(replicaTablesSQL); err != nil {
		return err
	}
	if err := utils.AddColumnIfNotExist(tx, "replica_state", "applied_cursor", "TEXT", "''", false); err != nil {
		return err
	}
	for _, spec := range syncUpdateTriggers {
		var exists int
		if err := tx.Get(&exists, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", spec.table); err != nil {
			return err
		}
		if exists == 0 {
			continue
		}
		if _, err := tx.Exec("DROP TRIGGER IF EXISTS " + spec.trigger); err != nil {
			return err
		}
		when := "OLD.mtime != NEW.mtime OR (OLD.synced = 1 AND NEW.synced = 1)"
		if spec.table == "collection" {
			when = "OLD.mtime != NEW.mtime OR (OLD.synced = 1 AND NEW.synced = 1 AND OLD.collection_path = NEW.collection_path)"
		}
		stmt := "CREATE TRIGGER " + spec.trigger + " AFTER UPDATE ON " + spec.table +
			" FOR EACH ROW WHEN " + when +
			" BEGIN UPDATE " + spec.table + " SET synced = 0 WHERE id = NEW.id; END"
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}

	return nil
}

// ensureV2_4ReplicaSchema idempotently adds replica tables/applied_cursor and
// repairs the collection_update trigger on existing v2.4 databases without
// disturbing rows, edits, tombs, or version.
func ensureV2_4ReplicaSchema(db *sqlx.DB) error {
	if db == nil {
		return nil
	}
	needsReplicaSchema := true
	var hasReplicaState int
	if err := db.Get(&hasReplicaState, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'replica_state'"); err != nil {
		return err
	}
	if hasReplicaState > 0 {
		var hasCursor int
		if err := db.Get(&hasCursor, "SELECT COUNT(*) FROM pragma_table_info('replica_state') WHERE name = 'applied_cursor'"); err != nil {
			return err
		}
		needsReplicaSchema = hasCursor == 0
	}

	needsCollectionTrigger := false
	var hasCollection int
	if err := db.Get(&hasCollection, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'collection'"); err != nil {
		return err
	}
	if hasCollection > 0 {
		var triggerSQL string
		err := db.Get(&triggerSQL, "SELECT COALESCE(sql, '') FROM sqlite_master WHERE type = 'trigger' AND name = 'collection_update'")
		if err != nil || !strings.Contains(triggerSQL, "OLD.collection_path = NEW.collection_path") {
			needsCollectionTrigger = true
		}
	}

	if !needsReplicaSchema && !needsCollectionTrigger {
		return nil
	}

	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if needsReplicaSchema {
		if _, err := tx.Exec(replicaTablesSQL); err != nil {
			return err
		}
		if err := utils.AddColumnIfNotExist(tx, "replica_state", "applied_cursor", "TEXT", "''", false); err != nil {
			return err
		}
	}
	if needsCollectionTrigger {
		if _, err := tx.Exec("DROP TRIGGER IF EXISTS collection_update"); err != nil {
			return err
		}
		if _, err := tx.Exec(`CREATE TRIGGER collection_update AFTER UPDATE ON collection FOR EACH ROW WHEN OLD.mtime != NEW.mtime OR (OLD.synced = 1 AND NEW.synced = 1 AND OLD.collection_path = NEW.collection_path) BEGIN UPDATE collection SET synced = 0 WHERE id = NEW.id; END`); err != nil {
			return err
		}
	}
	return tx.Commit()
}
