package sync_service

import (
	"clustta/internal/repository"
	"clustta/internal/repository/models"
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

func TestOverWriteProjectDataPreservesAssignerID(t *testing.T) {
	db := openProtectedPullDB(t)
	tx := db.MustBegin()
	defer tx.Rollback()

	data := ProjectData{
		Roles: []models.Role{{Id: "r-1", Name: "admin", MTime: 10}},
		Users: []models.User{
			{Id: "u-assigner", FirstName: "Admin", LastName: "User", Username: "admin", Email: "admin@example.com", RoleId: "r-1", MTime: 10},
			{Id: "u-assignee", FirstName: "Artist", LastName: "User", Username: "artist", Email: "artist@example.com", RoleId: "r-1", MTime: 10},
		},
		CollectionTypes: []models.CollectionType{{Id: "ct-1", Name: "generic", Icon: "folder", MTime: 10}},
		AssetTypes:      []models.AssetType{{Id: "at-1", Name: "Model", Icon: "box", MTime: 10}},
		Statuses:        []models.Status{{Id: "s-1", Name: "WIP", ShortName: "WIP", Color: "#111111", MTime: 10}},
		Collections:     []models.Collection{{Id: "c-1", Name: "Episodes", CollectionTypeId: "ct-1", MTime: 10}},
		CollectionAssignees: []models.CollectionAssignee{
			{Id: "ca-1", MTime: 42, CollectionId: "c-1", AssigneeId: "u-assignee", AssignerId: "u-assigner"},
		},
		Assets: []models.Asset{
			{
				Id: "a-1", Name: "Room", Extension: ".blend", CreatedAt: "2026-12-23T18:08:33+01:00", MTime: 42,
				StatusId: "s-1", AssetTypeId: "at-1", CollectionId: "c-1",
				AssigneeId: "u-assignee", AssignerId: "u-assigner",
			},
		},
	}

	if err := OverWriteProjectData(tx, data); err != nil {
		t.Fatalf("OverWriteProjectData failed: %v", err)
	}

	var assetAssigner string
	if err := tx.Get(&assetAssigner, `SELECT assigner_id FROM asset WHERE id = 'a-1'`); err != nil {
		t.Fatal(err)
	}
	if assetAssigner != "u-assigner" {
		t.Fatalf("expected asset assigner_id 'u-assigner', got %q", assetAssigner)
	}

	var colAssigner string
	var colMtime int
	if err := tx.QueryRow(`SELECT assigner_id, mtime FROM collection_assignee WHERE id = 'ca-1'`).Scan(&colAssigner, &colMtime); err != nil {
		t.Fatal(err)
	}
	if colAssigner != "u-assigner" || colMtime != 42 {
		t.Fatalf("expected collection_assignee assigner_id='u-assigner' mtime=42, got assigner_id=%q mtime=%d", colAssigner, colMtime)
	}
}
