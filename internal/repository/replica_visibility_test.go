package repository

import (
	"testing"

	"clustta/internal/repository/models"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

func TestFilterVisibleAssetsAndRevocation(t *testing.T) {
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(ProjectSchema); err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO config(name, value, mtime, synced) VALUES ('project_id', 'proj-1', 1, 1)`)

	assets := []models.Asset{
		{Id: "a-vis", Synced: true},
		{Id: "a-hid", Synced: true},
		{Id: "a-draft", Synced: false},
	}

	// Uninitialized replica returns all assets.
	tx := db.MustBegin()
	got, err := FilterVisibleAssets(tx, "u-1", assets)
	tx.Rollback()
	if err != nil || len(got) != 3 {
		t.Fatalf("expected 3 assets before init, got %d (err=%v)", len(got), err)
	}

	// Initialized with zero visible rows hides clean rows, keeps unpublished draft.
	db.MustExec(`INSERT INTO replica_state(account_id, project_id, applied_sync_token, replica_generation, access_revoked) VALUES ('u-1', 'proj-1', 'tok-1', 1, 0)`)
	tx = db.MustBegin()
	got, err = FilterVisibleAssets(tx, "u-1", assets)
	tx.Rollback()
	if err != nil || len(got) != 1 || got[0].Id != "a-draft" {
		t.Fatalf("expected only unpublished draft with empty visibility, got %+v (err=%v)", got, err)
	}

	// Adding a-vis reveals it alongside draft.
	db.MustExec(`INSERT INTO replica_visibility(account_id, scope, entity_id) VALUES ('u-1', 'asset', 'a-vis')`)
	tx = db.MustBegin()
	got, err = FilterVisibleAssets(tx, "u-1", assets)
	tx.Rollback()
	if err != nil || len(got) != 2 {
		t.Fatalf("expected 2 assets (visible + draft), got %+v (err=%v)", got, err)
	}

	// Project revocation hides everything.
	db.MustExec(`UPDATE replica_state SET access_revoked = 1 WHERE account_id = 'u-1' AND project_id = 'proj-1'`)
	tx = db.MustBegin()
	got, err = FilterVisibleAssets(tx, "u-1", assets)
	tx.Rollback()
	if err != nil || len(got) != 0 {
		t.Fatalf("expected 0 assets when revoked, got %+v (err=%v)", got, err)
	}
}
