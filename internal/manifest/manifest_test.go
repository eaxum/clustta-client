package manifest

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"clustta/internal/repository"
	"clustta/internal/utils"
	"github.com/klauspost/compress/zstd"
)

func zstdBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	return enc.EncodeAll(data, nil)
}

func TestManifestValidationAndDiscovery(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "game", "scenes")
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatal(err)
	}

	m := Manifest{
		Version:   SchemaVersion,
		Studio:    "studio-1",
		Project:   "proj-1",
		OutputDir: "assets",
		Assets: map[string]AssetSpec{
			"asset-1": {Tag: "approved"},
		},
	}
	manifestPath := filepath.Join(root, ManifestFilename)
	if err := SaveManifest(manifestPath, m); err != nil {
		t.Fatalf("SaveManifest: %v", err)
	}

	foundRoot, foundPath, ok, err := FindManifest(nested)
	if err != nil || !ok || foundRoot != root || foundPath != manifestPath {
		t.Fatalf("FindManifest got (%q, %q, %v, %v), want (%q, %q, true, nil)", foundRoot, foundPath, ok, err, root, manifestPath)
	}

	bad := m
	bad.Assets = map[string]AssetSpec{"asset-1": {Tag: "approved", Checkpoint: "cp-1"}}
	if err := bad.Validate(); err == nil {
		t.Fatal("expected error when both tag and checkpoint are set")
	}

	badOut := m
	badOut.OutputDir = "../escape"
	if err := badOut.Validate(); err == nil {
		t.Fatal("expected error when output_dir escapes repo root")
	}
}

func TestResolveDBPathPriority(t *testing.T) {
	root := t.TempDir()
	cache := t.TempDir()
	m := Manifest{Version: 1, Studio: "s1", Project: "p1"}

	gotLocal := ResolveDBPath(root, m, "")
	wantLocal := filepath.Join(root, LocalDataDirName, "p1.clst")
	if gotLocal != wantLocal {
		t.Fatalf("local DB path = %q, want %q", gotLocal, wantLocal)
	}

	gotCache := ResolveDBPath(root, m, cache)
	wantCache := filepath.Join(cache, "s1", "p1.clst")
	if gotCache != wantCache {
		t.Fatalf("cache DB path = %q, want %q", gotCache, wantCache)
	}
}

func TestResolveMaterializeCheckAndConflictGuard(t *testing.T) {
	repoRoot := t.TempDir()
	dbPath := filepath.Join(repoRoot, LocalDataDirName, "proj-1.clst")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		t.Fatal(err)
	}
	db, err := utils.OpenDb(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := utils.CreateSchema(db, repository.ProjectSchema); err != nil {
		t.Fatalf("CreateSchema: %v", err)
	}
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	for _, stmt := range []string{
		`INSERT INTO config (name, value, mtime) VALUES ('working_dir', '` + filepath.ToSlash(repoRoot) + `', 1700000000)`,
		`INSERT INTO role (id, mtime, name) VALUES ('r-admin', 1700000000, 'admin')`,
		`INSERT INTO user (id, mtime, added_at, first_name, last_name, username, email, role_id) VALUES ('u1', 1700000000, '2026-12-29T00:00:00Z', 'Test', 'User', 'u1', 'u1@example.com', 'r-admin')`,
		`INSERT INTO collection_type (id, mtime, name, icon) VALUES ('ct-gen', 1700000000, 'generic', 'folder')`,
		`INSERT INTO collection (id, created_at, mtime, name, collection_path, collection_type_id, parent_id) VALUES ('col-chars', '2026-12-29T00:00:00Z', 1700000000, 'characters', '/characters/', 'ct-gen', '')`,
		`INSERT INTO collection (id, created_at, mtime, name, collection_path, collection_type_id, parent_id) VALUES ('col-tex', '2026-12-29T00:00:00Z', 1700000000, 'textures', '/textures/', 'ct-gen', '')`,
		`INSERT INTO asset_type (id, mtime, name, icon) VALUES ('at-other', 1700000000, 'other', 'file')`,
		`INSERT INTO status (id, mtime, name, short_name, color) VALUES ('st-todo', 1700000000, 'Todo', 'TODO', '#999999')`,
		`INSERT INTO dependency_type (id, mtime, name) VALUES ('dt-linked', 1700000000, '` + repository.LinkedDependencyTypeName + `')`,
		`INSERT INTO asset (id, created_at, mtime, name, extension, status_id, asset_type_id, collection_id, assignee_id, assigner_id) VALUES ('a-bear', '2026-12-29T00:00:00Z', 1700000000, 'bear', '.blend', 'st-todo', 'at-other', 'col-chars', 'u1', 'u1')`,
		`INSERT INTO asset (id, created_at, mtime, name, extension, status_id, asset_type_id, collection_id, assignee_id, assigner_id) VALUES ('a-tex', '2026-12-29T00:00:00Z', 1700000000, 'bear_albedo', '.png', 'st-todo', 'at-other', 'col-tex', 'u1', 'u1')`,
		`INSERT INTO asset_checkpoint (id, created_at, mtime, asset_id, xxhash_checksum, time_modified, file_size, chunks, comment, author_id, group_id, version_number) VALUES ('cp-bear-1', '2026-12-29T00:00:00Z', 1700000000, 'a-bear', 'x1', 1700000000, 7, 'h-bear', 'v1', 'u1', 'g1', 1)`,
		`INSERT INTO asset_checkpoint (id, created_at, mtime, asset_id, xxhash_checksum, time_modified, file_size, chunks, comment, author_id, group_id, version_number) VALUES ('cp-tex-1', '2026-12-29T00:00:00Z', 1700000000, 'a-tex', 'x2', 1700000000, 6, 'h-tex', 'v1', 'u1', 'g1', 1)`,
		`INSERT INTO tag (id, mtime, name) VALUES ('t-approved', 1700000000, 'approved')`,
		`INSERT INTO asset_checkpoint_tag (id, mtime, asset_id, tag_id, checkpoint_id, synced) VALUES ('act-1', 1700000000, 'a-bear', 't-approved', 'cp-bear-1', 1)`,
		`INSERT INTO asset_dependency (id, mtime, asset_id, dependency_id, dependency_type_id, resolution_mode) VALUES ('edge-1', 1700000000, 'a-bear', 'a-tex', 'dt-linked', 'floating')`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			t.Fatalf("seed %s: %v", stmt, err)
		}
	}
	for _, chunk := range []struct {
		hash string
		data []byte
	}{
		{"h-bear", []byte("bear-v1")},
		{"h-tex", []byte("tex-v1")},
	} {
		compressed := zstdBytes(t, chunk.data)
		if _, err := tx.Exec(`INSERT INTO chunk (hash, data, size) VALUES (?, ?, ?)`, chunk.hash, compressed, len(chunk.data)); err != nil {
			t.Fatalf("seed chunk %s: %v", chunk.hash, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	m := Manifest{
		Version:   SchemaVersion,
		Studio:    "studio-1",
		Project:   "proj-1",
		OutputDir: "assets",
		Assets:    map[string]AssetSpec{"a-bear": {Tag: "approved"}},
	}

	plan, err := BuildSyncPlan(repoRoot, dbPath, m, nil, false, nil)
	if err != nil {
		t.Fatalf("BuildSyncPlan: %v", err)
	}
	if len(plan.Items) != 2 {
		t.Fatalf("expected 2 items (bear + texture dep), got %d", len(plan.Items))
	}

	lock, err := Materialize(context.Background(), repoRoot, plan, "", "u1", false, nil)
	if err != nil {
		t.Fatalf("Materialize: %v", err)
	}
	bearDisk := filepath.Join(repoRoot, "assets", "characters", "bear.blend")
	texDisk := filepath.Join(repoRoot, "assets", "textures", "bear_albedo.png")
	if b, err := os.ReadFile(bearDisk); err != nil || string(b) != "bear-v1" {
		t.Fatalf("bear file = %q (err=%v), want bear-v1", string(b), err)
	}
	if b, err := os.ReadFile(texDisk); err != nil || string(b) != "tex-v1" {
		t.Fatalf("tex file = %q (err=%v), want tex-v1", string(b), err)
	}

	// Offline check should pass.
	report, err := CheckLockfile(repoRoot, lock)
	if err != nil || !report.OK {
		t.Fatalf("CheckLockfile expected OK, got %#v (err=%v)", report, err)
	}

	// Modify bear locally -> check fails and materialize refuses without allowModified.
	if err := os.WriteFile(bearDisk, []byte("bear-local-edit"), 0644); err != nil {
		t.Fatal(err)
	}
	report, err = CheckLockfile(repoRoot, lock)
	if err != nil || report.OK {
		t.Fatalf("expected CheckLockfile failure after modification, got %#v", report)
	}
	conflictPlan, err := BuildSyncPlan(repoRoot, dbPath, m, &lock, true, nil)
	if err != nil {
		t.Fatalf("BuildSyncPlan conflict: %v", err)
	}
	if len(conflictPlan.Conflicts) != 1 {
		t.Fatalf("expected 1 conflict, got %v", conflictPlan.Conflicts)
	}
	if _, err := Materialize(context.Background(), repoRoot, conflictPlan, "", "u1", false, nil); err == nil {
		t.Fatal("expected Materialize to refuse overwriting modified file without allowModified")
	}
	if _, err := Materialize(context.Background(), repoRoot, conflictPlan, "", "u1", true, nil); err != nil {
		t.Fatalf("expected Materialize with allowModified=true to succeed: %v", err)
	}
	if b, _ := os.ReadFile(bearDisk); string(b) != "bear-v1" {
		t.Fatalf("expected bear restored to bear-v1, got %q", string(b))
	}

	// FindLocalDB and pull-all plan should discover .clustta/proj-1.clst and both assets.
	foundRoot, foundDB, ok, err := FindLocalDB(filepath.Join(repoRoot, "assets", "characters"))
	if err != nil || !ok || foundRoot != repoRoot || foundDB != dbPath {
		t.Fatalf("FindLocalDB got (%q, %q, %v, %v), want (%q, %q, true, nil)", foundRoot, foundDB, ok, err, repoRoot, dbPath)
	}
	allPlan, err := BuildPullAllPlan(repoRoot, dbPath, "studio-1", "proj-1", "all-out")
	if err != nil {
		t.Fatalf("BuildPullAllPlan: %v", err)
	}
	if len(allPlan.Items) != 2 || allPlan.Mode != "all" {
		t.Fatalf("unexpected allPlan: %#v", allPlan)
	}
	if _, err := Materialize(context.Background(), repoRoot, allPlan, "", "u1", false, nil); err != nil {
		t.Fatalf("Materialize allPlan: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(repoRoot, "all-out", "characters", "bear.blend")); err != nil || string(b) != "bear-v1" {
		t.Fatalf("all-out bear = %q (err=%v), want bear-v1", string(b), err)
	}
}
