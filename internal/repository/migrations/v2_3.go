package migrations

import (
	"clustta/internal/utils"

	"github.com/jmoiron/sqlx"
)

// MigrateV2_3 adds role scope and permanent trash deletion permissions.
func MigrateV2_3(tx *sqlx.Tx, _ string) error {
	if err := utils.AddColumnIfNotExist(tx, "role", "project_wide_scope", "BOOLEAN", "0", false); err != nil {
		return err
	}
	if err := utils.AddColumnIfNotExist(tx, "role", "purge_trash", "BOOLEAN", "0", false); err != nil {
		return err
	}
	_, err := tx.Exec(`
		UPDATE role SET project_wide_scope = 1
		WHERE lower(name) IN ('admin', 'production manager');
		UPDATE role SET purge_trash = 1
		WHERE lower(name) = 'admin';
	`)
	return err
}
