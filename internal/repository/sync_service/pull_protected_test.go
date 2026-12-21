package sync_service

import (
	"clustta/internal/repository"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

func openProtectedPullDB(t *testing.T) *sqlx.DB {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(repository.ProjectSchema); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestHasProtectedLocalStateDetectsAllProtectedCases(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*sqlx.DB)
		want  bool
	}{
		{"clean", func(db *sqlx.DB) {}, false},
		{"deferred", func(db *sqlx.DB) {
			db.MustExec(`INSERT INTO replica_state (account_id, project_id, has_deferred_updates) VALUES ('u-1', 'p-1', 1)`)
		}, true},
		{"revoked", func(db *sqlx.DB) {
			db.MustExec(`INSERT INTO replica_state (account_id, project_id, access_revoked) VALUES ('u-1', 'p-1', 1)`)
		}, true},
		{"conflict", func(db *sqlx.DB) {
			db.MustExec(`INSERT INTO replica_conflict (account_id, scope, entity_id) VALUES ('u-1', 'asset', 'a-1')`)
		}, true},
		{"pending_publish", func(db *sqlx.DB) {
			db.MustExec(`INSERT INTO replica_pending_publish (account_id, operation_id, project_id, expected_sync_token, intent_blob) VALUES ('u-1', 'op-1', 'p-1', 't-1', X'01')`)
		}, true},
		{"unsynced_row", func(db *sqlx.DB) {
			db.MustExec(`INSERT INTO tag (id, mtime, name, synced) VALUES ('t-1', 1, 'local', 0)`)
		}, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := openProtectedPullDB(t)
			tc.setup(db)
			tx := db.MustBegin()
			defer tx.Rollback()
			got, err := HasProtectedLocalState(tx, "u-1")
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
