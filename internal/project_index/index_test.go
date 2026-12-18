package projectindex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"clustta/internal/appdb"

	"github.com/jmoiron/sqlx"
)

func TestResolveEntryPrefersMostSpecificWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "Project")
	nested := filepath.Join(parent, "Nested")
	db := testCatalog(t, root, "account")
	addTestEntry(t, db, Entry{ProjectID: "parent", DatabasePath: filepath.Join(root, "parent.clst"), WorkingDirectory: parent})
	addTestEntry(t, db, Entry{ProjectID: "nested", DatabasePath: filepath.Join(root, "nested.clst"), WorkingDirectory: nested})

	entry, found, err := resolveEntry(db, filepath.Join(nested, "asset.blend"))
	if err != nil || !found || entry.ProjectID != "nested" {
		t.Fatalf("unexpected resolution: %#v, %t, %v", entry, found, err)
	}
}

func TestResolveEntryRejectsSiblingDirectory(t *testing.T) {
	root := t.TempDir()
	db := testCatalog(t, root, "account")
	addTestEntry(t, db, Entry{
		ProjectID: "project", DatabasePath: filepath.Join(root, "project.clst"),
		WorkingDirectory: filepath.Join(root, "Project"),
	})

	_, found, err := resolveEntry(db, filepath.Join(root, "Project Copy", "asset.blend"))
	if err != nil || found {
		t.Fatalf("unexpected sibling resolution: %t, %v", found, err)
	}
}

func TestCatalogKeepsReplicasAndUpdatesDatabasePathIdentity(t *testing.T) {
	root := t.TempDir()
	db := testCatalog(t, root, "account")
	firstPath := filepath.Join(root, "first.clst")
	secondPath := filepath.Join(root, "second.clst")
	addTestEntry(t, db, Entry{ProjectID: "project", DatabasePath: firstPath, WorkingDirectory: filepath.Join(root, "first")})
	addTestEntry(t, db, Entry{ProjectID: "project", DatabasePath: secondPath, WorkingDirectory: filepath.Join(root, "second")})
	addTestEntry(t, db, Entry{ProjectID: "remapped", DatabasePath: firstPath, WorkingDirectory: filepath.Join(root, "renamed")})

	var count int
	if err := db.Get(&count, "SELECT COUNT(*) FROM local_projects"); err != nil || count != 2 {
		t.Fatalf("expected two local replicas: %d, %v", count, err)
	}
	entry, found, err := resolveEntry(db, filepath.Join(root, "renamed", "asset.blend"))
	if err != nil || !found || entry.ProjectID != "remapped" {
		t.Fatalf("unexpected remap: %#v, %t, %v", entry, found, err)
	}
}

func TestCatalogMigratesLegacyIndexOnce(t *testing.T) {
	root := t.TempDir()
	workingDirectory := filepath.Join(root, "work")
	databasePath := filepath.Join(root, "test.clst")
	createProjectIndexFixture(t, databasePath, workingDirectory)
	legacyPath := filepath.Join(root, "project-indexes", "account.json")
	writeLegacyIndex(t, legacyPath, indexFile{
		Version: indexVersion,
		Entries: map[string]Entry{
			"project": {ProjectID: "stale", DatabasePath: databasePath, WorkingDirectory: filepath.Join(root, "old")},
		},
	})

	db, err := openCatalog(root, "account")
	if err != nil {
		t.Fatal(err)
	}
	entry, found, err := resolveEntry(db, filepath.Join(workingDirectory, "asset.blend"))
	if err != nil || !found || entry.ProjectID != "project-id" {
		t.Fatalf("unexpected imported metadata: %#v, %t, %v", entry, found, err)
	}
	if _, err = db.Exec("DELETE FROM local_projects"); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}

	db = testCatalog(t, root, "account")
	_, found, err = resolveEntry(db, filepath.Join(workingDirectory, "asset.blend"))
	if err != nil || found {
		t.Fatalf("legacy entries reimported after deletion: %t, %v", found, err)
	}
	if _, err = os.Stat(legacyPath); err != nil {
		t.Fatalf("legacy snapshot lost: %v", err)
	}
	other := testCatalog(t, root, "other-account")
	_, found, err = resolveEntry(other, filepath.Join(workingDirectory, "asset.blend"))
	if err != nil || found {
		t.Fatalf("another account resolved a project: %t, %v", found, err)
	}
}

func TestReadIndexFileIgnoresUnsupportedVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "account.json")
	writeLegacyIndex(t, path, indexFile{
		Version: indexVersion + 1,
		Entries: map[string]Entry{"project": {ProjectID: "project"}},
	})

	stored, err := readIndexFile(path)
	if err != nil || len(stored.Entries) != 0 {
		t.Fatalf("unexpected legacy index: %#v, %v", stored, err)
	}
}

func TestPrepareEntryCanonicalizesPaths(t *testing.T) {
	root := t.TempDir()
	entry, err := prepareEntry(Entry{
		ProjectID:        "project",
		DatabasePath:     filepath.Join(root, "metadata", "..", "project.clst"),
		WorkingDirectory: filepath.Join(root, "work", "."),
	})
	if err != nil {
		t.Fatal(err)
	}
	if entry.DatabasePath != filepath.Join(root, "project.clst") {
		t.Fatalf("unexpected database path: %q", entry.DatabasePath)
	}
	if entry.WorkingDirectory != filepath.Join(root, "work") {
		t.Fatalf("unexpected working directory: %q", entry.WorkingDirectory)
	}
	if entry.UpdatedAt == "" {
		t.Fatal("expected an update timestamp")
	}
}

func testCatalog(t *testing.T, root, accountID string) *sqlx.DB {
	t.Helper()
	db, err := openCatalog(root, accountID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func addTestEntry(t *testing.T, db *sqlx.DB, entry Entry) {
	t.Helper()
	entry, err := prepareEntry(entry)
	if err != nil {
		t.Fatal(err)
	}
	if err = upsertEntries(db, []indexedEntry{{Entry: entry}}); err != nil {
		t.Fatal(err)
	}
}

func writeLegacyIndex(t *testing.T, path string, index indexFile) {
	t.Helper()
	data, err := json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogUpgradesInitialSchema(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	database := filepath.Join(root, "project.clst")
	db, err := appdb.Open(filepath.Join(root, "account", "catalog.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("CREATE TABLE local_projects (database_key TEXT PRIMARY KEY, database_path TEXT NOT NULL, project_id TEXT NOT NULL, project_name TEXT NOT NULL, studio_name TEXT NOT NULL, working_directory TEXT NOT NULL, working_directory_key TEXT NOT NULL, updated_at TEXT NOT NULL, source_fingerprint TEXT NOT NULL DEFAULT ''); PRAGMA user_version = 1;"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO local_projects (database_key, database_path, project_id, project_name, studio_name, working_directory, working_directory_key, updated_at) VALUES (?,?,?,?,?,?,?,?)", pathKey(database), database, "project", "Project", "Personal", work, pathKey(work), "2026-12-18T00:00:00Z"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db = testCatalog(t, root, "account")
	entry, found, err := resolveEntry(db, filepath.Join(work, "asset.blend"))
	if err != nil || !found || entry.ProjectID != "project" {
		t.Fatalf("schema migration lost index entry: %#v, %v", entry, err)
	}
	var version int
	if err = db.Get(&version, "PRAGMA user_version"); err != nil || version != catalogVersion {
		t.Fatalf("invalid schema version: %d, %v", version, err)
	}
	var count int
	if err = db.Get(&count, "SELECT COUNT(*) FROM projects"); err != nil {
		t.Fatal(err)
	}
}
