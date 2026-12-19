package services

import (
	"clustta/internal/auth_service"
	"clustta/internal/repository"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/zalando/go-keyring"
)

func TestAssetRestoreRequiresUpdatePermissionAndScope(t *testing.T) {
	projectPath := setupTrashRestoreProject(t)
	trashService := TrashService{}

	items, err := trashService.GetTrashs(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	if trashItemCanRestore(items, "scoped-asset") {
		t.Fatal("expected delete permission without update permission to deny restore")
	}
	if err = trashService.Restore(projectPath, "scoped-asset", "asset"); err == nil {
		t.Fatal("expected restore without update permission to fail")
	}
	assertDeniedRestoreUnchanged(t, projectPath, "scoped-asset")

	updateTrashRestoreRole(t, projectPath, true, false)
	items, err = trashService.GetTrashs(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	if !trashItemCanRestore(items, "scoped-asset") {
		t.Fatal("expected collection scope to allow restore")
	}
	if trashItemCanRestore(items, "unscoped-asset") {
		t.Fatal("expected asset outside collection scope to deny restore")
	}
	if !trashItemCanRestore(items, "assigned-asset") {
		t.Fatal("expected direct asset assignment to allow restore")
	}

	if err = trashService.Restore(projectPath, "unscoped-asset", "asset"); err == nil {
		t.Fatal("expected restore outside scope to fail")
	}
	assertDeniedRestoreUnchanged(t, projectPath, "unscoped-asset")

	for _, assetID := range []string{"scoped-asset", "assigned-asset"} {
		if err = trashService.Restore(projectPath, assetID, "asset"); err != nil {
			t.Fatal(err)
		}
		assertAssetTrashed(t, projectPath, assetID, false)
	}

	updateTrashRestoreRole(t, projectPath, true, true)
	if err = trashService.Restore(projectPath, "unscoped-asset", "asset"); err != nil {
		t.Fatal(err)
	}
	assertAssetTrashed(t, projectPath, "unscoped-asset", false)
}

func setupTrashRestoreProject(t *testing.T) string {
	t.Helper()
	keyring.MockInit()
	auth_service.ResetAccountCache()
	t.Cleanup(func() {
		auth_service.ResetAccountCache()
		keyring.MockInit()
	})
	if err := auth_service.AddAccountToken(auth_service.NewOfflineAccountToken()); err != nil {
		t.Fatal(err)
	}

	projectDirectory := t.TempDir()
	projectPath := filepath.Join(projectDirectory, "trash-restore.clst")
	db := sqlx.MustOpen("sqlite3", projectPath)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	db.MustExec(repository.ProjectSchema)
	db.MustExec(`
		INSERT INTO role (id, mtime, name, update_asset, delete_asset, project_wide_scope)
		VALUES ('scoped-role', 1, 'scoped', 0, 1, 0);
		INSERT INTO user (id, mtime, added_at, first_name, last_name, username, email, role_id)
		VALUES ('offline-user', 1, 1, 'Offline', 'User', 'offline', 'offline@local', 'scoped-role');
		INSERT INTO collection_type (id, mtime, name, icon)
		VALUES ('collection-type', 1, 'Folder', 'folder');
		INSERT INTO asset_type (id, mtime, name, icon)
		VALUES ('asset-type', 1, 'Asset', 'asset');
		INSERT INTO status (id, mtime, name, short_name, color)
		VALUES ('status', 1, 'Ready', 'RDY', '#fff');
		INSERT INTO collection (id, created_at, mtime, name, description, collection_type_id, parent_id)
		VALUES
			('scoped-collection', 1, 1, 'Scoped', '', 'collection-type', ''),
			('unscoped-collection', 1, 1, 'Unscoped', '', 'collection-type', '');
		INSERT INTO collection_assignee (id, mtime, collection_id, assignee_id, assigner_id)
		VALUES ('collection-assignee', 1, 'scoped-collection', 'offline-user', 'offline-user');
		INSERT INTO asset (
			id, created_at, mtime, name, description, extension, status_id, asset_type_id,
			collection_id, assignee_id, trashed, synced
		) VALUES
			('scoped-asset', 1, 1, 'Scoped asset', '', '.blend', 'status', 'asset-type', 'scoped-collection', '', 1, 1),
			('unscoped-asset', 1, 1, 'Unscoped asset', '', '.blend', 'status', 'asset-type', 'unscoped-collection', '', 1, 1),
			('assigned-asset', 1, 1, 'Assigned asset', '', '.blend', 'status', 'asset-type', 'unscoped-collection', 'offline-user', 1, 1);
	`)
	db.MustExec(
		"INSERT INTO config (name, value, mtime) VALUES ('working_dir', ?, 1)",
		projectDirectory,
	)
	return projectPath
}

func updateTrashRestoreRole(t *testing.T, projectPath string, updateAsset, projectWide bool) {
	t.Helper()
	db := sqlx.MustOpen("sqlite3", projectPath)
	defer db.Close()
	if _, err := db.Exec(
		"UPDATE role SET update_asset = ?, project_wide_scope = ? WHERE id = 'scoped-role'",
		updateAsset,
		projectWide,
	); err != nil {
		t.Fatal(err)
	}
}

func trashItemCanRestore(items []RecycleItem, id string) bool {
	for _, item := range items {
		if item.Id == id {
			return item.CanRestore
		}
	}
	return false
}

func assertAssetTrashed(t *testing.T, projectPath, assetID string, expected bool) {
	t.Helper()
	db := sqlx.MustOpen("sqlite3", projectPath)
	defer db.Close()
	var trashed bool
	if err := db.Get(&trashed, "SELECT trashed FROM asset WHERE id = ?", assetID); err != nil {
		t.Fatal(err)
	}
	if trashed != expected {
		t.Fatalf("expected asset %s trashed=%t", assetID, expected)
	}
}

func assertDeniedRestoreUnchanged(t *testing.T, projectPath, assetID string) {
	t.Helper()
	db := sqlx.MustOpen("sqlite3", projectPath)
	defer db.Close()
	var state struct {
		Trashed bool `db:"trashed"`
		MTime   int  `db:"mtime"`
		Synced  bool `db:"synced"`
	}
	if err := db.Get(&state, "SELECT trashed, mtime, synced FROM asset WHERE id = ?", assetID); err != nil {
		t.Fatal(err)
	}
	if !state.Trashed || state.MTime != 1 || !state.Synced {
		t.Fatalf("expected denied restore to leave %s unchanged, got %#v", assetID, state)
	}
}
