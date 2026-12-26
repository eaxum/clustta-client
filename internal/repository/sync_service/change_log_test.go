package sync_service

import (
	"clustta/internal/repository"
	"clustta/internal/repository/models"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

func openChangeLogTestDB(t *testing.T) (*sqlx.DB, *sqlx.Tx) {
	t.Helper()
	db, err := sqlx.Open("sqlite3", filepath.Join(t.TempDir(), "project.clst"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(repository.ProjectSchema); err != nil {
		db.Close()
		t.Fatal(err)
	}
	tx, err := db.Beginx()
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		tx.Rollback()
		db.Close()
	})
	return db, tx
}

func insertChangeLogAsset(t *testing.T, tx *sqlx.Tx, id, name string) {
	t.Helper()
	_, err := tx.Exec(`
		INSERT INTO asset (
			id, created_at, mtime, name, extension, status_id, asset_type_id, synced
		) VALUES (?, 1, 1, ?, 'blend', 'status', 'type', 1)
	`, id, name)
	if err != nil {
		t.Fatal(err)
	}
}

func TestCheckpointTagAndTaggedDependencyAppearInChangeSummary(t *testing.T) {
	_, tx := openChangeLogTestDB(t)
	insertChangeLogAsset(t, tx, "shot", "Shot")
	insertChangeLogAsset(t, tx, "boy", "Boy")
	tx.MustExec("INSERT INTO dependency_type (id, mtime, name, synced) VALUES ('linked', 1, 'linked', 1)")
	tx.MustExec("INSERT INTO tag (id, mtime, name, synced) VALUES ('approved', 1, 'approved', 1)")
	tx.MustExec(`INSERT INTO asset_checkpoint (
		id, created_at, mtime, asset_id, xxhash_checksum, time_modified,
		file_size, chunks, comment, author_id, group_id, synced
	) VALUES ('boy-cp', 1, 1, 'boy', 'hash', 1, 1, '', 'release', 'author', 'group', 1)`)
	tx.MustExec("INSERT INTO asset_tag (id, mtime, asset_id, tag_id, synced) VALUES ('boy-tag', 1, 'boy', 'approved', 0)")
	tx.MustExec("INSERT INTO asset_checkpoint_tag (id, mtime, asset_id, tag_id, checkpoint_id, synced) VALUES ('boy-approved', 1, 'boy', 'approved', 'boy-cp', 0)")
	tx.MustExec(`INSERT INTO asset_dependency (
		id, mtime, asset_id, dependency_id, dependency_type_id,
		resolution_mode, asset_checkpoint_tag_id, synced
	) VALUES ('shot-boy', 1, 'shot', 'boy', 'linked', 'tagged', 'boy-approved', 0)`)

	summary, err := LoadChangeSummary(tx)
	if err != nil {
		t.Fatal(err)
	}
	foundCheckpointTag := false
	foundDependency := false
	foundDuplicateAssetTag := false
	for _, asset := range summary.Assets {
		for _, child := range asset.Children {
			switch child.Source {
			case "asset_checkpoint_tag":
				foundCheckpointTag = child.Description == "approved on release"
			case "asset_dependency":
				foundDependency = child.Description == "Boy - approved" && child.ChangeType == "modified"
			case "asset_tag":
				foundDuplicateAssetTag = true
			}
		}
	}
	if !foundCheckpointTag || !foundDependency || foundDuplicateAssetTag {
		t.Fatalf("unexpected change summary: %+v", summary)
	}

	tx.MustExec("UPDATE asset_dependency SET synced = 1 WHERE id = 'shot-boy'")
	tx.MustExec("UPDATE asset_tag SET synced = 1 WHERE id = 'boy-tag'")
	unsynced, err := IsUnsynced(tx)
	if err != nil {
		t.Fatal(err)
	}
	if !unsynced {
		t.Fatal("expected checkpoint tag assignment to make the project unsynced")
	}
}

func TestDiscardAssetDependencyChangeRestoresRemoteSelector(t *testing.T) {
	_, tx := openChangeLogTestDB(t)
	insertChangeLogAsset(t, tx, "shot", "Shot")
	insertChangeLogAsset(t, tx, "boy", "Boy")
	tx.MustExec("INSERT INTO dependency_type (id, mtime, name, synced) VALUES ('linked', 1, 'linked', 1)")
	tx.MustExec(`INSERT INTO asset_checkpoint (
		id, created_at, mtime, asset_id, xxhash_checksum, time_modified,
		file_size, chunks, author_id, group_id, synced
	) VALUES ('boy-cp', 1, 1, 'boy', 'hash', 1, 1, '', 'author', 'group', 1)`)
	tx.MustExec(`INSERT INTO asset_dependency (
		id, mtime, asset_id, dependency_id, dependency_type_id,
		resolution_mode, checkpoint_id, synced
	) VALUES ('shot-boy', 2, 'shot', 'boy', 'linked', 'pinned', 'boy-cp', 0)`)

	serverData := ProjectData{AssetDependencies: []models.AssetDependency{{
		Id: "shot-boy", MTime: 1, AssetId: "shot", DependencyId: "boy",
		DependencyTypeId: "linked", Synced: true,
	}}}
	if err := DiscardAssetDependencyChange(tx, serverData, "shot-boy"); err != nil {
		t.Fatal(err)
	}
	dependency := models.AssetDependency{}
	if err := tx.Get(&dependency, "SELECT * FROM asset_dependency WHERE id = 'shot-boy'"); err != nil {
		t.Fatal(err)
	}
	if dependency.ResolutionMode != "floating" || dependency.CheckpointId != nil || !dependency.Synced {
		t.Fatalf("expected the remote floating selector, got %+v", dependency)
	}
}

func TestDiscardTagChangeRemovesLocalTagAndTombstone(t *testing.T) {
	_, tx := openChangeLogTestDB(t)
	tx.MustExec("INSERT INTO tag (id, mtime, name, synced) VALUES ('local-tag', 1, 'Local tag', 0)")

	summary, err := LoadChangeSummary(tx)
	if err != nil {
		t.Fatal(err)
	}
	if len(summary.Other) != 1 || summary.Other[0].Source != "tag" {
		t.Fatalf("expected one project tag change, got %+v", summary.Other)
	}
	if err = DiscardTagChange(tx, ProjectData{}, "local-tag"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = tx.Get(&count, "SELECT COUNT(*) FROM tag WHERE id = 'local-tag'"); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("expected the local tag to be removed")
	}
	if err = tx.Get(&count, "SELECT COUNT(*) FROM tomb WHERE id = 'local-tag' AND table_name = 'tag'"); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("expected the local tag tombstone to be cancelled")
	}
}

func TestDiscardAssetChangesClearsRelationTombstones(t *testing.T) {
	_, tx := openChangeLogTestDB(t)
	insertChangeLogAsset(t, tx, "shot", "Shot")
	insertChangeLogAsset(t, tx, "boy", "Boy")
	tx.MustExec("INSERT INTO dependency_type (id, mtime, name, synced) VALUES ('linked', 1, 'linked', 1)")
	tx.MustExec("INSERT INTO tag (id, mtime, name, synced) VALUES ('approved', 1, 'approved', 1)")
	tx.MustExec(`INSERT INTO asset_checkpoint (
		id, created_at, mtime, asset_id, xxhash_checksum, time_modified,
		file_size, chunks, author_id, group_id, synced
	) VALUES ('boy-cp', 1, 1, 'boy', 'hash', 1, 1, '', 'author', 'group', 1)`)
	tx.MustExec("INSERT INTO asset_tag (id, mtime, asset_id, tag_id, synced) VALUES ('boy-tag', 1, 'boy', 'approved', 1)")
	tx.MustExec("INSERT INTO asset_checkpoint_tag (id, mtime, asset_id, tag_id, checkpoint_id, synced) VALUES ('boy-approved', 1, 'boy', 'approved', 'boy-cp', 1)")
	tx.MustExec(`INSERT INTO asset_dependency (
		id, mtime, asset_id, dependency_id, dependency_type_id,
		resolution_mode, asset_checkpoint_tag_id, synced
	) VALUES ('shot-boy', 1, 'shot', 'boy', 'linked', 'tagged', 'boy-approved', 1)`)

	if err := DiscardAssetChanges(tx, ProjectData{}, "boy"); err != nil {
		t.Fatal(err)
	}
	var relationTombCount int
	if err := tx.Get(&relationTombCount, `
		SELECT COUNT(*) FROM tomb WHERE table_name IN (
			'asset_dependency', 'asset_checkpoint_tag', 'asset_tag', 'asset_checkpoint'
		)
	`); err != nil {
		t.Fatal(err)
	}
	if relationTombCount != 0 {
		t.Fatalf("expected discarded relation tombstones to be cleared, got %d", relationTombCount)
	}
}

func TestLoadChangeSummaryIncludesAllProjectLevelTablesAndTombs(t *testing.T) {
	_, tx := openChangeLogTestDB(t)
	tx.MustExec(`INSERT INTO role (id, mtime, name, synced) VALUES ('r-1', 1, 'Lead', 0)`)
	tx.MustExec(`INSERT INTO user (id, mtime, added_at, first_name, last_name, username, email, role_id, synced)
		VALUES ('u-1', 1, '2026-12-26T00:00:00Z', 'Ada', 'Lovelace', 'ada', 'ada@example.com', 'r-1', 0)`)
	tx.MustExec(`INSERT INTO status (id, mtime, name, short_name, color, synced) VALUES ('s-1', 1, 'Review', 'REV', '#00ff00', 0)`)
	tx.MustExec(`INSERT INTO dependency_type (id, mtime, name, synced) VALUES ('dt-1', 1, 'rig', 0)`)
	tx.MustExec(`INSERT INTO asset_type (id, mtime, name, icon, synced) VALUES ('at-1', 1, 'Character', 'person', 0)`)
	tx.MustExec(`INSERT INTO collection_type (id, mtime, name, icon, synced) VALUES ('ct-1', 1, 'Sequence', 'folder', 0)`)
	tx.MustExec(`INSERT INTO workflow (id, mtime, name, synced) VALUES ('wf-1', 1, 'Film', 0)`)
	tx.MustExec(`INSERT INTO integration_project (id, mtime, integration_id, external_project_id, external_project_name, synced)
		VALUES ('ip-1', 1, 'kitsu', 'ext-1', 'Demo Show', 0)`)
	tx.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('dcc_prelaunch_hooks', '{}', 1, 0)`)
	tx.MustExec(`INSERT INTO tomb (id, mtime, table_name, synced) VALUES ('old-role', 1, 'role', 0)`)

	summary, err := LoadChangeSummary(tx)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, item := range summary.Other {
		found[item.Source+":"+item.ID+":"+item.ChangeType] = true
	}
	wants := []string{
		"role:r-1:modified",
		"user:u-1:new",
		"status:s-1:modified",
		"dependency_type:dt-1:modified",
		"asset_type:at-1:modified",
		"collection_type:ct-1:modified",
		"workflow:wf-1:modified",
		"integration_project:ip-1:modified",
		"config:dcc_prelaunch_hooks:modified",
		"role:old-role:deleted",
	}
	for _, want := range wants {
		if !found[want] {
			t.Fatalf("missing %q in summary.Other: %+v", want, summary.Other)
		}
	}
	if summary.TotalCount != len(summary.Other) {
		t.Fatalf("expected total_count=%d, got %d", len(summary.Other), summary.TotalCount)
	}
}

func TestDiscardAllChangesClearsIntegrationsAndSyncableConfigs(t *testing.T) {
	_, tx := openChangeLogTestDB(t)
	tx.MustExec(`INSERT INTO integration_project (id, mtime, integration_id, external_project_id, external_project_name, synced)
		VALUES ('ip-local', 1, 'kitsu', 'ext-local', 'Local Show', 0)`)
	tx.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('dcc_prelaunch_hooks', '{"local":true}', 1, 0)`)
	tx.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('project_preview', 'local-preview', 1, 0)`)

	serverData := ProjectData{
		ProjectPreview: "remote-preview",
		ProjectConfigs: []repository.ProjectConfig{{
			Name:  repository.PreLaunchHooksConfig,
			Value: `{"remote":true}`,
			Mtime: 5,
		}},
		IntegrationProjects: []models.IntegrationProject{{
			Id: "ip-remote", MTime: 5, IntegrationId: "kitsu",
			ExternalProjectId: "ext-remote", ExternalProjectName: "Remote Show",
			ApiUrl: "https://example.com", SyncOptions: "{}", Enabled: true, Synced: true,
		}},
	}
	if err := DiscardAllChanges(tx, serverData); err != nil {
		t.Fatal(err)
	}

	var ipID string
	if err := tx.Get(&ipID, "SELECT id FROM integration_project"); err != nil || ipID != "ip-remote" {
		t.Fatalf("expected ip-remote, got %q (err=%v)", ipID, err)
	}
	var hooksVal, previewVal string
	if err := tx.Get(&hooksVal, "SELECT value FROM config WHERE name = 'dcc_prelaunch_hooks' AND synced = 1"); err != nil || hooksVal != `{"remote":true}` {
		t.Fatalf("expected remote hooks config, got %q (err=%v)", hooksVal, err)
	}
	if err := tx.Get(&previewVal, "SELECT value FROM config WHERE name = 'project_preview' AND synced = 1"); err != nil || previewVal != "remote-preview" {
		t.Fatalf("expected remote preview config, got %q (err=%v)", previewVal, err)
	}
}

func TestDiscardSingleItemRestoresLegacyFallbackScopes(t *testing.T) {
	_, tx := openChangeLogTestDB(t)
	tx.MustExec(`INSERT INTO role (id, mtime, name, synced) VALUES ('r-1', 2, 'EditedRole', 0)`)
	tx.MustExec(`INSERT INTO dependency_type (id, mtime, name, synced) VALUES ('dt-1', 2, 'edited', 0)`)
	tx.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('dcc_prelaunch_hooks', '{"local":true}', 2, 0)`)

	serverData := ProjectData{
		Roles:           []models.Role{{Id: "r-1", MTime: 1, Name: "ServerRole", Synced: true}},
		DependencyTypes: []models.DependencyType{{Id: "dt-1", MTime: 1, Name: "linked", Synced: true}},
		ProjectConfigs: []repository.ProjectConfig{{
			Name: repository.PreLaunchHooksConfig, Value: `{"server":true}`, Mtime: 1,
		}},
	}
	for _, tc := range []struct{ scope, id string }{
		{"role", "r-1"},
		{"dependency_type", "dt-1"},
		{"config", repository.PreLaunchHooksConfig},
	} {
		if err := DiscardSingleItem(tx, serverData, tc.scope, tc.id); err != nil {
			t.Fatalf("DiscardSingleItem(%s, %s) failed: %v", tc.scope, tc.id, err)
		}
	}

	var roleName, dtName, hooksVal string
	tx.Get(&roleName, "SELECT name FROM role WHERE id = 'r-1' AND synced = 1")
	tx.Get(&dtName, "SELECT name FROM dependency_type WHERE id = 'dt-1' AND synced = 1")
	tx.Get(&hooksVal, "SELECT value FROM config WHERE name = 'dcc_prelaunch_hooks' AND synced = 1")
	if roleName != "ServerRole" || dtName != "linked" || hooksVal != `{"server":true}` {
		t.Fatalf("unexpected legacy fallback restore: role=%q dt=%q hooks=%q", roleName, dtName, hooksVal)
	}
}
