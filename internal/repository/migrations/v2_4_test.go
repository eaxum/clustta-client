package migrations

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

func openV2_4TestTx(t *testing.T) *sqlx.Tx {
	t.Helper()
	db := sqlx.MustOpen("sqlite3", ":memory:")
	t.Cleanup(func() { db.Close() })
	db.MustExec(`
		CREATE TABLE asset_checkpoint (
			id TEXT PRIMARY KEY,
			created_at DATETIME NOT NULL,
			asset_id TEXT NOT NULL,
			trashed BOOLEAN DEFAULT 0 NOT NULL
		);
	`)
	tx := db.MustBegin()
	t.Cleanup(func() { tx.Rollback() })
	return tx
}

func checkpointVersions(t *testing.T, tx *sqlx.Tx) map[string]int64 {
	t.Helper()
	rows := []struct {
		Id            string `db:"id"`
		VersionNumber int64  `db:"version_number"`
	}{}
	if err := tx.Select(&rows, "SELECT id, version_number FROM asset_checkpoint"); err != nil {
		t.Fatal(err)
	}
	versions := map[string]int64{}
	for _, row := range rows {
		versions[row.Id] = row.VersionNumber
	}
	return versions
}

func TestMigrateV2_4AddsColumnAndIndex(t *testing.T) {
	tx := openV2_4TestTx(t)
	if err := MigrateV2_4(tx, ""); err != nil {
		t.Fatal(err)
	}

	var columnCount int
	if err := tx.Get(&columnCount,
		"SELECT COUNT(*) FROM pragma_table_info('asset_checkpoint') WHERE name = 'version_number'"); err != nil {
		t.Fatal(err)
	}
	if columnCount != 1 {
		t.Fatal("version_number column missing")
	}

	var indexCount int
	if err := tx.Get(&indexCount,
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_asset_checkpoint_version'"); err != nil {
		t.Fatal(err)
	}
	if indexCount != 1 {
		t.Fatal("idx_asset_checkpoint_version index missing")
	}
}

func TestMigrateV2_4BackfillsByCreationOrder(t *testing.T) {
	tx := openV2_4TestTx(t)
	tx.MustExec(`
		INSERT INTO asset_checkpoint (id, created_at, asset_id, trashed) VALUES
			('a-third', 300, 'asset-1', 0),
			('a-first', 100, 'asset-1', 0),
			('a-second', 200, 'asset-1', 1),
			('b-first', 100, 'asset-2', 0),
			('b-second', 200, 'asset-2', 0);
	`)
	if err := MigrateV2_4(tx, ""); err != nil {
		t.Fatal(err)
	}

	versions := checkpointVersions(t, tx)
	expected := map[string]int64{
		"a-first": 1, "a-second": 2, "a-third": 3,
		"b-first": 1, "b-second": 2,
	}
	for id, want := range expected {
		if versions[id] != want {
			t.Fatalf("expected %s to have version %d, got %d", id, want, versions[id])
		}
	}
}

func TestMigrateV2_4BackfillsMixedCreatedAtTypes(t *testing.T) {
	tx := openV2_4TestTx(t)
	tx.MustExec(`
		INSERT INTO asset_checkpoint (id, created_at, asset_id, trashed) VALUES
			('epoch-row', 1000, 'asset-1', 0),
			('text-row', '1970-01-01T00:20:00Z', 'asset-1', 0);
	`)
	if err := MigrateV2_4(tx, ""); err != nil {
		t.Fatal(err)
	}

	versions := checkpointVersions(t, tx)
	if versions["epoch-row"] != 1 || versions["text-row"] != 2 {
		t.Fatalf("unexpected versions: %v", versions)
	}
}

func TestMigrateV2_4ContinuesAfterExistingMaximum(t *testing.T) {
	tx := openV2_4TestTx(t)
	tx.MustExec(`ALTER TABLE asset_checkpoint ADD COLUMN version_number INTEGER DEFAULT 0 NOT NULL;`)
	tx.MustExec(`
		INSERT INTO asset_checkpoint (id, created_at, asset_id, trashed, version_number) VALUES
			('numbered', 100, 'asset-1', 0, 5),
			('unnumbered', 200, 'asset-1', 0, 0);
	`)
	if err := MigrateV2_4(tx, ""); err != nil {
		t.Fatal(err)
	}

	versions := checkpointVersions(t, tx)
	if versions["numbered"] != 5 {
		t.Fatalf("existing number was changed: %v", versions)
	}
	if versions["unnumbered"] != 6 {
		t.Fatalf("expected backfill to continue at 6, got %d", versions["unnumbered"])
	}
}

func TestMigrateV2_4SecondRunIsNoOp(t *testing.T) {
	tx := openV2_4TestTx(t)
	tx.MustExec(`
		INSERT INTO asset_checkpoint (id, created_at, asset_id, trashed) VALUES
			('a-first', 100, 'asset-1', 0),
			('a-second', 200, 'asset-1', 0);
	`)
	if err := MigrateV2_4(tx, ""); err != nil {
		t.Fatal(err)
	}
	before := checkpointVersions(t, tx)
	if err := MigrateV2_4(tx, ""); err != nil {
		t.Fatal(err)
	}
	after := checkpointVersions(t, tx)
	for id, want := range before {
		if after[id] != want {
			t.Fatalf("second run changed %s from %d to %d", id, want, after[id])
		}
	}
}

func TestMigrateV2_4TiebreaksById(t *testing.T) {
	tx := openV2_4TestTx(t)
	tx.MustExec(`
		INSERT INTO asset_checkpoint (id, created_at, asset_id, trashed) VALUES
			('zzz', 100, 'asset-1', 0),
			('aaa', 100, 'asset-1', 0);
	`)
	if err := MigrateV2_4(tx, ""); err != nil {
		t.Fatal(err)
	}
	versions := checkpointVersions(t, tx)
	if versions["aaa"] != 1 || versions["zzz"] != 2 {
		t.Fatalf("id tiebreak not applied: %v", versions)
	}
}

func TestMigrateV2_4OrdersNumericTextCreatedAt(t *testing.T) {
	db := sqlx.MustOpen("sqlite3", ":memory:")
	defer db.Close()
	// TEXT affinity keeps numeric strings as text; unixepoch() returns NULL for
	// epoch-sized numeric strings, which would otherwise sort them first.
	db.MustExec(`
		CREATE TABLE asset_checkpoint (
			id TEXT PRIMARY KEY,
			created_at TEXT NOT NULL,
			asset_id TEXT NOT NULL
		);
		INSERT INTO asset_checkpoint (id, created_at, asset_id) VALUES
			('a-numeric-text', '1700000000', 'asset-1'),
			('b-early-text', '2020-01-01T00:00:00Z', 'asset-1'),
			('c-late-text', '2024-01-01T00:00:00Z', 'asset-1');
	`)
	tx := db.MustBegin()
	defer tx.Rollback()
	if err := MigrateV2_4(tx, ""); err != nil {
		t.Fatal(err)
	}
	versions := checkpointVersions(t, tx)
	if versions["b-early-text"] != 1 || versions["a-numeric-text"] != 2 || versions["c-late-text"] != 3 {
		t.Fatalf("numeric text created_at not ordered by value: %v", versions)
	}
}

// v2_3ProjectSchema derives the full 2.3 project schema from the current one:
// 2.4 only adds asset_checkpoint.version_number and its index.
func v2_3ProjectSchema(t *testing.T) (current, previous string) {
	t.Helper()
	raw, err := os.ReadFile("../schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	current = strings.ReplaceAll(string(raw), "\r\n", "\n")
	previous = current
	for _, line := range []string{
		"    version_number INTEGER DEFAULT 0 NOT NULL,\n",
		"CREATE INDEX IF NOT EXISTS idx_asset_checkpoint_version ON asset_checkpoint(asset_id, version_number);\n",
	} {
		if !strings.Contains(previous, line) {
			t.Fatalf("schema.sql no longer contains %q", line)
		}
		previous = strings.Replace(previous, line, "", 1)
	}
	return current, previous
}

func TestRunMigrationsFromV2_3(t *testing.T) {
	schema, v2_3Schema := v2_3ProjectSchema(t)
	db := sqlx.MustOpen("sqlite3", filepath.Join(t.TempDir(), "project.clst"))
	defer db.Close()
	db.MustExec(v2_3Schema)
	db.MustExec(`
		INSERT OR REPLACE INTO config (name, value, mtime, synced) VALUES
			('version', '2.3', 1, 1);
		INSERT INTO asset_checkpoint (
			id, created_at, mtime, asset_id, xxhash_checksum, time_modified,
			file_size, chunks, author_id, group_id, trashed
		) VALUES
			('a-second', '1970-01-01T00:20:00Z', 1, 'asset-a', 'hash', 1, 1, '', 'author', 'group', 0),
			('a-first', 1000, 1, 'asset-a', 'hash', 1, 1, '', 'author', 'group', 1),
			('b-first', 1000, 1, 'asset-b', 'hash', 1, 1, '', 'author', 'group', 0);
	`)

	if err := RunMigrations(db, "2.3", schema); err != nil {
		t.Fatal(err)
	}

	var version string
	if err := db.Get(&version, "SELECT value FROM config WHERE name = 'version'"); err != nil {
		t.Fatal(err)
	}
	if version != LatestVersion {
		t.Fatalf("unexpected migrated version: %s", version)
	}
	tx := db.MustBegin()
	defer tx.Rollback()
	versions := checkpointVersions(t, tx)
	if versions["a-first"] != 1 || versions["a-second"] != 2 || versions["b-first"] != 1 {
		t.Fatalf("unexpected backfill: %v", versions)
	}
	var indexCount int
	if err := tx.Get(&indexCount,
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_asset_checkpoint_version'"); err != nil {
		t.Fatal(err)
	}
	if indexCount != 1 {
		t.Fatal("version index missing after migration")
	}
}

func TestMigrateV2_4CreatesReplicaTablesIdempotently(t *testing.T) {
	raw, err := os.ReadFile("../schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	db := sqlx.MustOpen("sqlite3", filepath.Join(t.TempDir(), "project.clst"))
	defer db.Close()
	db.MustExec(string(raw))
	db.MustExec(`INSERT OR REPLACE INTO config (name, value, mtime, synced) VALUES ('version', '2.3', 1, 1), ('sync_token', 'tok-dirty', 1, 0)`)

	if err := RunMigrations(db, "2.3", string(raw)); err != nil {
		t.Fatal(err)
	}
	// Run migration helper directly a second time to verify idempotency.
	tx := db.MustBegin()
	if err := MigrateV2_4(tx, string(raw)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	var version string
	var token string
	var synced bool
	if err := db.Get(&version, "SELECT value FROM config WHERE name = 'version'"); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&token, "SELECT value FROM config WHERE name = 'sync_token'"); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&synced, "SELECT synced FROM config WHERE name = 'sync_token'"); err != nil {
		t.Fatal(err)
	}
	if version != "2.4" || token != "tok-dirty" || synced {
		t.Fatalf("unexpected migrated state: version=%s token=%s synced=%v", version, token, synced)
	}

	for _, table := range []string{
		"replica_state",
		"replica_baseline",
		"replica_visibility",
		"replica_conflict",
		"replica_pending_publish",
	} {
		var count int
		if err := db.Get(&count, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("missing table %s", table)
		}
	}
}

func TestRunMigrationsPreparesExistingV2_4WithoutAppliedCursor(t *testing.T) {
	raw, err := os.ReadFile("../schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	oldV2_4 := strings.Replace(strings.ReplaceAll(string(raw), "\r\n", "\n"), "    applied_cursor TEXT NOT NULL DEFAULT '',\n", "", 1)
	db := sqlx.MustOpen("sqlite3", filepath.Join(t.TempDir(), "project.clst"))
	defer db.Close()
	db.MustExec(oldV2_4)
	db.MustExec(`INSERT OR REPLACE INTO config (name, value, mtime, synced) VALUES ('version', '2.4', 1, 1)`)
	db.MustExec(`INSERT INTO replica_state (account_id, project_id, applied_sync_token, replica_generation, updated_at) VALUES ('u-1', 'p-1', 'tok-1', 2, 10)`)

	if err := RunMigrations(db, "2.4", string(raw)); err != nil {
		t.Fatal(err)
	}
	// Second open is a safe no-op.
	if err := RunMigrations(db, "2.4", string(raw)); err != nil {
		t.Fatal(err)
	}

	var colCount int
	if err := db.Get(&colCount, "SELECT COUNT(*) FROM pragma_table_info('replica_state') WHERE name = 'applied_cursor'"); err != nil {
		t.Fatal(err)
	}
	if colCount != 1 {
		t.Fatalf("expected applied_cursor column added on existing 2.4 DB")
	}
	var tok, cur string
	if err := db.QueryRow("SELECT applied_sync_token, applied_cursor FROM replica_state WHERE account_id = 'u-1' AND project_id = 'p-1'").Scan(&tok, &cur); err != nil {
		t.Fatal(err)
	}
	if tok != "tok-1" || cur != "" {
		t.Fatalf("unexpected preserved state: token=%q cursor=%q", tok, cur)
	}
}

func TestRunMigrationsRepairsCollectionUpdateTriggerOnExistingV2_4(t *testing.T) {
	raw, err := os.ReadFile("../schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	db := sqlx.MustOpen("sqlite3", filepath.Join(t.TempDir(), "project.clst"))
	defer db.Close()
	db.MustExec(string(raw))
	db.MustExec(`INSERT OR REPLACE INTO config (name, value, mtime, synced) VALUES ('version', '2.4', 1, 1)`)
	// Simulate an existing v2.4 database that already has applied_cursor but still carries the old trigger.
	db.MustExec(`DROP TRIGGER IF EXISTS collection_update`)
	db.MustExec(`CREATE TRIGGER collection_update AFTER UPDATE ON collection FOR EACH ROW WHEN OLD.mtime != NEW.mtime OR (OLD.synced = 1 AND NEW.synced = 1) BEGIN UPDATE collection SET synced = 0 WHERE id = NEW.id; END`)

	if err := RunMigrations(db, "2.4", string(raw)); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(db, "2.4", string(raw)); err != nil {
		t.Fatal(err)
	}

	var version string
	if err := db.Get(&version, "SELECT value FROM config WHERE name = 'version'"); err != nil {
		t.Fatal(err)
	}
	if version != "2.4" {
		t.Fatalf("expected version to stay 2.4, got %s", version)
	}

	db.MustExec(`
		INSERT INTO collection_type (id, mtime, name, icon, synced) VALUES ('generic-collection', 1, 'generic', 'folder', 1);
		INSERT INTO collection (id, created_at, mtime, name, description, collection_type_id, parent_id, synced) VALUES
			('assets', '2026-10-29', 1, 'Assets', '', 'generic-collection', '', 1),
			('character', '2026-10-29', 2, 'character', '', 'generic-collection', 'assets', 0),
			('billy', '2026-10-29', 3, 'billy', '', 'generic-collection', 'character', 0),
			('publish', '2026-10-29', 4, 'publish', '', 'generic-collection', 'billy', 0);
	`)

	var rootSynced bool
	if err := db.Get(&rootSynced, "SELECT synced FROM collection WHERE id = 'assets'"); err != nil {
		t.Fatal(err)
	}
	if !rootSynced {
		t.Fatalf("expected root collection assets to remain synced after path trigger")
	}
	var dirtyIDs []string
	if err := db.Select(&dirtyIDs, "SELECT id FROM collection WHERE synced = 0 ORDER BY mtime"); err != nil {
		t.Fatal(err)
	}
	if len(dirtyIDs) != 3 || dirtyIDs[0] != "character" || dirtyIDs[1] != "billy" || dirtyIDs[2] != "publish" {
		t.Fatalf("unexpected dirty collections: %v", dirtyIDs)
	}
}
