package migrations

import (
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

func TestMigrateV2_3AddsRoleScopeAndPurgePermission(t *testing.T) {
	db := sqlx.MustOpen("sqlite3", ":memory:")
	defer db.Close()
	db.MustExec(`
		CREATE TABLE role (id TEXT PRIMARY KEY, name TEXT NOT NULL);
		INSERT INTO role VALUES
			('admin', 'Admin'),
			('manager', 'Production Manager'),
			('artist', 'Artist');
	`)
	tx := db.MustBegin()
	defer tx.Rollback()

	if err := MigrateV2_3(tx, ""); err != nil {
		t.Fatal(err)
	}

	assertRoleScope(t, tx, "admin", true, true)
	assertRoleScope(t, tx, "manager", true, false)
	assertRoleScope(t, tx, "artist", false, false)
}

func assertRoleScope(t *testing.T, tx *sqlx.Tx, roleID string, projectWide, purgeTrash bool) {
	t.Helper()
	var actualProjectWide, actualPurgeTrash bool
	if err := tx.QueryRowx(
		"SELECT project_wide_scope, purge_trash FROM role WHERE id = ?",
		roleID,
	).Scan(&actualProjectWide, &actualPurgeTrash); err != nil {
		t.Fatal(err)
	}
	if actualProjectWide != projectWide || actualPurgeTrash != purgeTrash {
		t.Fatalf("unexpected permissions for %s: project_wide_scope=%t purge_trash=%t", roleID, actualProjectWide, actualPurgeTrash)
	}
}
