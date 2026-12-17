package sync_service

import (
	"clustta/internal/repository"
	"clustta/internal/utils"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

func openUnsyncedTestDB(t *testing.T) (string, *sqlx.DB) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "project.clst")
	db, err := sqlx.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(repository.ProjectSchema); err != nil {
		db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	return dbPath, db
}

func assertUnsyncedMatchesLoadChangedData(t *testing.T, db *sqlx.DB, want bool) {
	t.Helper()
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	got, err := HasUnsyncedChanges(tx)
	if err != nil {
		t.Fatalf("HasUnsyncedChanges: %v", err)
	}
	data, err := LoadChangedData(tx)
	if err != nil {
		t.Fatalf("LoadChangedData: %v", err)
	}
	wantFromLoad := !data.IsEmpty()
	if got != wantFromLoad || got != want {
		t.Fatalf("HasUnsyncedChanges=%v, !LoadChangedData.IsEmpty()=%v, want=%v", got, wantFromLoad, want)
	}
}

func TestHasUnsyncedChangesParity(t *testing.T) {
	dbPath, db := openUnsyncedTestDB(t)

	// Clean DB has zero unsynced rows.
	assertUnsyncedMatchesLoadChangedData(t, db, false)

	// Dirty asset row.
	if _, err := db.Exec(`
		INSERT INTO asset (id, created_at, mtime, name, extension, status_id, asset_type_id, synced)
		VALUES ('asset-1', 1, 1, 'hero', 'blend', 'status', 'type', 0)
	`); err != nil {
		t.Fatal(err)
	}
	assertUnsyncedMatchesLoadChangedData(t, db, true)

	// Verify OpenDbReadOnly reads the same state without write PRAGMAs.
	roDB, err := utils.OpenDbReadOnly(dbPath)
	if err != nil {
		t.Fatalf("OpenDbReadOnly: %v", err)
	}
	roTx, err := roDB.Beginx()
	if err != nil {
		_ = roDB.Close()
		t.Fatal(err)
	}
	unsynced, roErr := HasUnsyncedChanges(roTx)
	_ = roTx.Rollback()
	_ = roDB.Close()
	if roErr != nil || !unsynced {
		t.Fatalf("OpenDbReadOnly HasUnsyncedChanges = (%v, %v), want (true, nil)", unsynced, roErr)
	}

	// Mark asset synced and verify tomb dirty detection.
	if _, err := db.Exec(`UPDATE asset SET synced = 1 WHERE id = 'asset-1'`); err != nil {
		t.Fatal(err)
	}
	assertUnsyncedMatchesLoadChangedData(t, db, false)

	if _, err := db.Exec(`INSERT INTO tomb (id, mtime, table_name, synced) VALUES ('tomb-1', 1, 'asset', 0)`); err != nil {
		t.Fatal(err)
	}
	assertUnsyncedMatchesLoadChangedData(t, db, true)

	if _, err := db.Exec(`UPDATE tomb SET synced = 1 WHERE id = 'tomb-1'`); err != nil {
		t.Fatal(err)
	}
	assertUnsyncedMatchesLoadChangedData(t, db, false)

	// Syncable config dirty detection.
	if _, err := db.Exec(`INSERT INTO config (name, value, mtime, synced) VALUES (?, '{}', 1, 0)`, repository.PreLaunchHooksConfig); err != nil {
		t.Fatal(err)
	}
	assertUnsyncedMatchesLoadChangedData(t, db, true)
}
