package projectindex

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

func TestInspectProjectReadsIndexMetadata(t *testing.T) {
	root := t.TempDir()
	workingDirectory := filepath.Join(root, "working")
	if err := os.MkdirAll(workingDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	databasePath := filepath.Join(root, "project.clst")
	createProjectIndexFixture(t, databasePath, workingDirectory)

	entry, err := inspectProject(databasePath, "account")
	if err != nil {
		t.Fatal(err)
	}
	if entry.ProjectID != "project-id" || entry.ProjectName != "project" {
		t.Fatalf("unexpected project identity: %#v", entry)
	}
	if entry.StudioName != "Test Studio" {
		t.Fatalf("unexpected Studio: %q", entry.StudioName)
	}
	if entry.WorkingDirectory != workingDirectory {
		t.Fatalf("unexpected working directory: %q", entry.WorkingDirectory)
	}
	if _, err = inspectProject(databasePath, "other-account"); !errors.Is(err, errProjectNotVisible) {
		t.Fatalf("expected project visibility error, got %v", err)
	}
}

func TestSourceFingerprintTracksUncheckpointedWALChanges(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "test.clst")
	createProjectIndexFixture(t, path, root)
	db, err := sqlx.Connect("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("PRAGMA journal_mode = WAL; PRAGMA wal_autocheckpoint = 0;"); err != nil {
		t.Fatal(err)
	}
	before, err := sourceFingerprint(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("UPDATE config SET value = 'renamed' WHERE name = 'project_name'"); err != nil {
		t.Fatal(err)
	}
	after, err := sourceFingerprint(path)
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Fatal("uncheckpointed project write did not change source fingerprint")
	}
}

func createProjectIndexFixture(
	t *testing.T,
	databasePath string,
	workingDirectory string,
) {
	t.Helper()
	database, err := sqlx.Connect("sqlite3", databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	_, err = database.Exec(`
		CREATE TABLE config (name TEXT PRIMARY KEY, value TEXT);
		CREATE TABLE user (id TEXT PRIMARY KEY);
		INSERT INTO user (id) VALUES ('account');
		INSERT INTO config (name, value) VALUES
			('project_id', 'project-id'),
			('project_name', 'project'),
			('studio_name', 'Test Studio'),
			('working_dir', ?);
	`, workingDirectory)
	if err != nil {
		t.Fatal(err)
	}
}
