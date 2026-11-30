package repository

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"clustta/internal/repository/models"

	"github.com/jmoiron/sqlx"
)

func addBuildPlanCheckpoint(t *testing.T, tx *sqlx.Tx, assetId, checkpointId string, createdAt int) {
	t.Helper()
	groupId := checkpointId + "-group"
	insertTestCheckpoint(t, tx, checkpointId, assetId, groupId, createdAt)
}

func TestDependencyBuildPlanUsesExactSelectorsAndDetectsConflicts(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	if _, err := tx.Exec(
		"INSERT INTO config (name, value, mtime) VALUES ('working_dir', ?, 1)",
		t.TempDir(),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`
		INSERT INTO status (id, mtime, name, short_name) VALUES ('status', 1, 'Todo', 'todo');
		INSERT INTO asset_type (id, mtime, name, icon) VALUES ('asset-type', 1, 'Asset', 'asset');
	`); err != nil {
		t.Fatal(err)
	}
	insertDependencyType(t, tx)
	for _, assetId := range []string{"root", "left", "right", "boy", "prop"} {
		insertDependencyAsset(t, tx, assetId)
	}
	addBuildPlanCheckpoint(t, tx, "root", "root-cp", 1)
	addBuildPlanCheckpoint(t, tx, "left", "left-cp", 2)
	addBuildPlanCheckpoint(t, tx, "right", "right-cp", 3)
	addBuildPlanCheckpoint(t, tx, "boy", "boy-cp-1", 4)
	addBuildPlanCheckpoint(t, tx, "boy", "boy-cp-2", 5)
	insertTestCheckpoint(t, tx, "release-boy", "boy", "release", 6)
	insertTestCheckpoint(t, tx, "release-prop", "prop", "release", 7)
	tag, err := SetCheckpointTag(tx, "", "animation-approved", "release-boy")
	if err != nil {
		t.Fatal(err)
	}

	edges := []struct {
		id           string
		owner        string
		dependency   string
		mode         string
		checkpointId *string
	}{
		{id: "root-left", owner: "root", dependency: "left", mode: DependencyResolutionFloating},
		{id: "root-right", owner: "root", dependency: "right", mode: DependencyResolutionFloating},
		{id: "left-boy", owner: "left", dependency: "boy", mode: DependencyResolutionPinned, checkpointId: stringReference("boy-cp-1")},
		{id: "right-boy", owner: "right", dependency: "boy", mode: DependencyResolutionFloating},
	}
	for _, edge := range edges {
		if _, err := AddDependencyWithSelector(
			tx,
			edge.id,
			edge.owner,
			edge.dependency,
			"reference",
			edge.mode,
			edge.checkpointId,
			nil,
		); err != nil {
			t.Fatal(err)
		}
	}

	plan, err := ResolveDependencyBuildPlan(tx, "root")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Conflicts) != 0 {
		t.Fatalf("expected a compatible plan, got %+v", plan.Conflicts)
	}
	if len(plan.Entries) != 4 || plan.Entries[len(plan.Entries)-1].AssetId != "root" {
		t.Fatalf("expected dependency-first entries ending in root, got %+v", plan.Entries)
	}
	depths := map[string]int{}
	for _, entry := range plan.Entries {
		depths[entry.AssetId] = entry.DependencyDepth
	}
	if depths["root"] != 0 || depths["left"] != 1 || depths["right"] != 1 || depths["boy"] != 2 {
		t.Fatalf("expected root, direct, and transitive dependency depths, got %+v", depths)
	}
	boyEntry := models.DependencyBuildPlanEntry{}
	for _, entry := range plan.Entries {
		if entry.AssetId == "boy" {
			boyEntry = entry
		}
	}
	if boyEntry.CheckpointId != "boy-cp-1" || boyEntry.ResolutionMode != DependencyResolutionPinned {
		t.Fatalf("expected the pin to override floating, got %+v", boyEntry)
	}
	secondPlan, err := ResolveDependencyBuildPlan(tx, "root")
	if err != nil {
		t.Fatal(err)
	}
	if secondPlan.Fingerprint != plan.Fingerprint {
		t.Fatal("expected unchanged dependency metadata to produce the same fingerprint")
	}
	assertGraphMatchesBuildPlan(t, tx, plan)

	if _, err = UpdateDependencySelector(
		tx,
		"right-boy",
		DependencyResolutionTagged,
		nil,
		&tag.Id,
	); err != nil {
		t.Fatal(err)
	}
	conflictingPlan, err := ResolveDependencyBuildPlan(tx, "root")
	if err != nil {
		t.Fatal(err)
	}
	if len(conflictingPlan.Conflicts) != 1 || conflictingPlan.Conflicts[0].AssetId != "boy" {
		t.Fatalf("expected one boy checkpoint conflict, got %+v", conflictingPlan.Conflicts)
	}
	assertGraphMatchesBuildPlan(t, tx, conflictingPlan)
}

func assertGraphMatchesBuildPlan(t *testing.T, tx *sqlx.Tx, buildPlan models.DependencyBuildPlan) {
	t.Helper()
	graphPlan, err := ResolveDependencyGraphPlan(tx, buildPlan.RootAssetId)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(graphPlan.Conflicts, buildPlan.Conflicts) {
		t.Fatalf("graph conflicts differ from build: %+v", graphPlan.Conflicts)
	}
	if len(graphPlan.Entries) != len(buildPlan.Entries) {
		t.Fatalf("graph and build entry counts differ: %d != %d", len(graphPlan.Entries), len(buildPlan.Entries))
	}
	for i, entry := range graphPlan.Entries {
		buildEntry := buildPlan.Entries[i]
		if entry.AssetId != buildEntry.AssetId || entry.CheckpointId != buildEntry.CheckpointId || entry.DependencyEdgeId != buildEntry.DependencyEdgeId {
			t.Fatalf("graph checkpoint selection differs from build: %+v != %+v", entry, buildEntry)
		}
	}
}

func TestDependencyGraphPlanSkipsBuildReadiness(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	workingDir := t.TempDir()
	if _, err := tx.Exec("INSERT INTO config (name, value, mtime) VALUES ('working_dir', ?, 1)", workingDir); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`
		INSERT INTO status (id, mtime, name, short_name) VALUES ('status', 1, 'Todo', 'todo');
		INSERT INTO asset_type (id, mtime, name, icon) VALUES ('asset-type', 1, 'Asset', 'asset');
	`); err != nil {
		t.Fatal(err)
	}
	insertDependencyAsset(t, tx, "root")
	addBuildPlanCheckpoint(t, tx, "root", "root-cp", 1)
	assetPath := filepath.Join(workingDir, "root.blend")
	if err := os.WriteFile(assetPath, []byte("modified asset"), 0600); err != nil {
		t.Fatal(err)
	}
	buildPlan, err := ResolveDependencyBuildPlan(tx, "root")
	if err != nil {
		t.Fatal(err)
	}
	if len(buildPlan.Entries) != 1 {
		t.Fatalf("expected one build entry, got %+v", buildPlan.Entries)
	}
	entry := buildPlan.Entries[0]
	if !entry.MissingChunks || entry.FileStatus != "modified" || !entry.RequiresOverwrite {
		t.Fatalf("build readiness checks were skipped: %+v", entry)
	}
	assertGraphMatchesBuildPlan(t, tx, buildPlan)

	// A directory at the asset path makes any attempt to hash it fail.
	if err = os.Remove(assetPath); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(assetPath, 0700); err != nil {
		t.Fatal(err)
	}
	assertGraphMatchesBuildPlan(t, tx, buildPlan)
	if _, err = ResolveDependencyBuildPlan(tx, "root"); err == nil {
		t.Fatal("expected build readiness to reject an unreadable asset")
	}
	if _, err = tx.Exec("DROP TABLE chunk"); err != nil {
		t.Fatal(err)
	}
	assertGraphMatchesBuildPlan(t, tx, buildPlan)
	if _, err = ResolveDependencyBuildPlan(tx, "root"); err == nil || !strings.Contains(err.Error(), "chunk") {
		t.Fatalf("expected build readiness to query chunks, got %v", err)
	}
	graphPlan, err := ResolveDependencyGraphPlan(tx, "root")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(graphPlan)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"missing_chunks", "file_status", "requires_overwrite"} {
		if strings.Contains(string(payload), field) {
			t.Fatalf("graph response exposes unchecked build field %s", field)
		}
	}
}

func TestDependencyBuildPlanGroupsCollectionAssets(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	if _, err := tx.Exec(
		"INSERT INTO config (name, value, mtime) VALUES ('working_dir', ?, 1)",
		t.TempDir(),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`
		INSERT INTO status (id, mtime, name, short_name) VALUES ('status', 1, 'Todo', 'todo');
		INSERT INTO asset_type (id, mtime, name, icon) VALUES ('asset-type', 1, 'Asset', 'asset');
		INSERT INTO collection_type (id, mtime, name, icon) VALUES ('collection-type', 1, 'Folder', 'folder');
		INSERT INTO collection (id, created_at, mtime, name, collection_type_id, parent_id)
		VALUES ('frames', 1, 1, 'Frames', 'collection-type', '');
	`); err != nil {
		t.Fatal(err)
	}
	insertDependencyType(t, tx)
	insertDependencyAsset(t, tx, "root")
	insertDependencyAsset(t, tx, "frame")
	if _, err := tx.Exec("UPDATE asset SET collection_id = 'frames', extension = '.exr' WHERE id = 'frame'"); err != nil {
		t.Fatal(err)
	}
	addBuildPlanCheckpoint(t, tx, "root", "root-cp", 1)
	addBuildPlanCheckpoint(t, tx, "frame", "frame-cp", 2)
	if _, err := tx.Exec(`
		INSERT INTO collection_dependency (id, mtime, asset_id, dependency_id, dependency_type_id)
		VALUES ('frames-edge', 1, 'root', 'frames', 'reference')
	`); err != nil {
		t.Fatal(err)
	}

	plan, err := ResolveDependencyBuildPlan(tx, "root")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range plan.Entries {
		if entry.AssetId != "frame" {
			continue
		}
		if entry.AssetName != "frame" || entry.AssetExtension != ".exr" {
			t.Fatalf("missing asset display metadata: %+v", entry)
		}
		if entry.DependencyCollectionId != "frames" || entry.DependencyCollectionName != "Frames" {
			t.Fatalf("missing collection grouping metadata: %+v", entry)
		}
		return
	}
	t.Fatal("collection dependency entry was not resolved")
}

func TestAssetCheckpointLatestIndexMatchesPlannerLookup(t *testing.T) {
	_, tx := openDependencyTestDB(t)
	indexColumns := []struct {
		Name string `db:"name"`
	}{}
	if err := tx.Select(&indexColumns, "SELECT name FROM pragma_index_info('idx_asset_checkpoint_latest') ORDER BY seqno"); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(indexColumns))
	for _, column := range indexColumns {
		names = append(names, column.Name)
	}
	if !reflect.DeepEqual(names, []string{"asset_id", "trashed", "created_at"}) {
		t.Fatalf("unexpected latest-checkpoint index columns: %v", names)
	}
}

func BenchmarkDependencyBuildPlanLargeCollection(b *testing.B) {
	db, err := sqlx.Open("sqlite3", filepath.Join(b.TempDir(), "project.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(ProjectSchema); err != nil {
		b.Fatal(err)
	}
	tx, err := db.Beginx()
	if err != nil {
		b.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`
		INSERT INTO config (name, value, mtime) VALUES ('working_dir', '/missing', 1);
		INSERT INTO status (id, mtime, name, short_name) VALUES ('status', 1, 'Todo', 'todo');
		INSERT INTO asset_type (id, mtime, name, icon) VALUES ('asset-type', 1, 'Asset', 'asset');
		INSERT INTO collection_type (id, mtime, name, icon) VALUES ('collection-type', 1, 'Folder', 'folder');
		INSERT INTO dependency_type (id, mtime, name) VALUES ('reference', 1, 'Reference');
		INSERT INTO collection (id, created_at, mtime, name, collection_type_id, parent_id)
		VALUES ('frames', 1, 1, 'Frames', 'collection-type', '');
		INSERT INTO asset (id, created_at, mtime, name, extension, status_id, asset_type_id)
		VALUES ('root', 1, 1, 'root', '.blend', 'status', 'asset-type');
		INSERT INTO asset_checkpoint (
			id, created_at, mtime, asset_id, xxhash_checksum, time_modified,
			file_size, chunks, author_id, group_id
		) VALUES ('root-cp', 1, 1, 'root', 'root', 1, 1, 'root-chunk', 'author', 'root-group');
		INSERT INTO collection_dependency (id, mtime, asset_id, dependency_id, dependency_type_id)
		VALUES ('frames-edge', 1, 'root', 'frames', 'reference');
	`); err != nil {
		b.Fatal(err)
	}
	assetStatement, err := tx.Prepare(`
		INSERT INTO asset (
			id, created_at, mtime, name, extension, status_id, asset_type_id, collection_id
		) VALUES (?, 1, 1, ?, '.exr', 'status', 'asset-type', 'frames')
	`)
	if err != nil {
		b.Fatal(err)
	}
	defer assetStatement.Close()
	checkpointStatement, err := tx.Prepare(`
		INSERT INTO asset_checkpoint (
			id, created_at, mtime, asset_id, xxhash_checksum, time_modified,
			file_size, chunks, author_id, group_id
		) VALUES (?, ?, 1, ?, ?, 1, 1, ?, 'author', ?)
	`)
	if err != nil {
		b.Fatal(err)
	}
	defer checkpointStatement.Close()
	for index := range 4000 {
		assetId := fmt.Sprintf("frame-%04d", index)
		checkpointId := assetId + "-cp"
		if _, err = assetStatement.Exec(assetId, assetId); err != nil {
			b.Fatal(err)
		}
		if _, err = checkpointStatement.Exec(
			checkpointId,
			index+2,
			assetId,
			checkpointId,
			checkpointId+"-chunk",
			checkpointId+"-group",
		); err != nil {
			b.Fatal(err)
		}
	}

	b.ResetTimer()
	for range b.N {
		plan, resolveErr := ResolveDependencyBuildPlan(tx, "root")
		if resolveErr != nil {
			b.Fatal(resolveErr)
		}
		if len(plan.Entries) != 4001 {
			b.Fatalf("expected 4001 entries, got %d", len(plan.Entries))
		}
	}
}
