package projectindex

import (
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
)

func TestSearchVisibilityFailsClosedWithInitializedReplicaState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proj.clst")
	createSearchFixture(t, path, "proj-1", "Studio", "u-1")
	db := sqlx.MustOpen("sqlite3", path)
	defer db.Close()

	// Initialize replica_state with zero visible entities.
	db.MustExec(`INSERT INTO replica_state (account_id, project_id, access_revoked) VALUES ('u-1', 'proj-1', 0)`)

	tx := db.MustBegin()
	defer tx.Rollback()
	assets, cols, err := searchVisibility(tx, "u-1", true)
	if err != nil {
		t.Fatal(err)
	}
	if assets == nil || len(assets) != 0 || cols == nil || len(cols) != 0 {
		t.Fatalf("expected fail-closed empty visibility slices, got assets=%v cols=%v", assets, cols)
	}

	// Revoked state hides project from authorizeSearchSource.
	tx.MustExec(`UPDATE replica_state SET access_revoked = 1 WHERE account_id = 'u-1' AND project_id = 'proj-1'`)
	src := searchSource{ProjectID: "proj-1", StudioName: "Studio", DatabasePath: path}
	if _, err := authorizeSearchSource(tx, src, "u-1"); err != errProjectNotVisible {
		t.Fatalf("expected errProjectNotVisible when access_revoked=1, got %v", err)
	}
}
