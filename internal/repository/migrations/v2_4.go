package migrations

import (
	"clustta/internal/utils"

	"github.com/jmoiron/sqlx"
)

// MigrateV2_4 adds the immutable per-asset checkpoint version number and
// backfills existing checkpoints by creation order.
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

	// Force a full pull on the next sync so the studio's numbers replace the
	// local backfill. Only a token that is already synced is cleared: an
	// unsynced token marks pending local work that must still be pushed.
	// Without config.synced a pending token cannot be told apart, so keep it;
	// the studio rotates its token in its own 2.4 migration, which forces the
	// full pull anyway.
	hasSyncedColumn, err := utils.IsColumnExist(tx, "config", "synced")
	if err != nil || !hasSyncedColumn {
		return err
	}
	_, err = tx.Exec(`
		UPDATE config SET value = '' WHERE name = 'sync_token' AND synced = 1
	`)
	return err
}
