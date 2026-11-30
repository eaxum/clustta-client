package sync_service

import (
	"clustta/internal/repository"
	"clustta/internal/repository/models"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

func TestWriteAndLoadProjectDataPreservesTrash(t *testing.T) {
	db := sqlx.MustOpen("sqlite3", filepath.Join(t.TempDir(), "project.db"))
	defer db.Close()
	db.MustExec(repository.ProjectSchema)
	db.MustExec(`
		INSERT INTO collection_type (id, mtime, name, icon) VALUES ('collection-type', 1, 'Folder', 'folder');
		INSERT INTO asset_type (id, mtime, name, icon) VALUES ('asset-type', 1, 'Asset', 'asset');
		INSERT INTO status (id, mtime, name, short_name, color) VALUES ('status', 1, 'Ready', 'RDY', '#fff');
		INSERT INTO role (id, mtime, name, view_asset, create_asset) VALUES ('role', 1, 'admin', 1, 1);
		INSERT INTO user (id, mtime, added_at, first_name, last_name, username, email, role_id)
		VALUES ('user', 1, 1, 'Test', 'User', 'user', 'user@example.com', 'role');
		INSERT INTO collection (id, created_at, mtime, name, description, collection_type_id, parent_id)
		VALUES ('collection', 1, 1, 'Collection', '', 'collection-type', '');
		INSERT INTO asset (id, created_at, mtime, name, extension, status_id, asset_type_id, collection_id)
		VALUES ('asset', 1, 1, 'Asset', '.blend', 'status', 'asset-type', 'collection');
		INSERT INTO asset_checkpoint
			(id, created_at, mtime, asset_id, xxhash_checksum, time_modified, file_size, chunks, author_id)
		VALUES ('checkpoint', 1, 1, 'asset', 'hash', 1, 1, '', 'user');
		INSERT INTO template (id, mtime, name, extension, xxhash_checksum, file_size, chunks)
		VALUES ('template', 1, 'Template', '.blend', 'hash', 1, '');
	`)
	db.MustExec("INSERT INTO config (name, value, mtime) VALUES ('working_dir', ?, 1)", t.TempDir())

	tx := db.MustBegin()
	defer tx.Rollback()
	data := trashedProjectData(t, tx)
	if err := WriteProjectData(tx, data, false); err != nil {
		t.Fatal(err)
	}
	assertTrashState(t, tx, true)

	loaded, err := LoadUserData(tx, "user")
	if err != nil {
		t.Fatal(err)
	}
	if !containsTrashedAsset(loaded.Assets, "asset") ||
		!containsTrashedCollection(loaded.Collections, "collection") ||
		!containsTrashedCheckpoint(loaded.AssetCheckpoints, "checkpoint") ||
		!containsTrashedTemplate(loaded.Templates, "template") {
		t.Fatal("expected all trashed records in synchronized project data")
	}

	setProjectDataTrash(&data, false, 3)
	if err = WriteProjectData(tx, data, false); err != nil {
		t.Fatal(err)
	}
	assertTrashState(t, tx, false)

	setProjectDataTrash(&data, true, 4)
	if err = WriteProjectData(tx, data, false); err != nil {
		t.Fatal(err)
	}
	if err = repository.ClearTrash(tx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"asset", "collection", "checkpoint", "template"} {
		var count int
		if err = tx.Get(&count, "SELECT COUNT(*) FROM tomb WHERE id = ?", id); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("expected purge tombstone for %s", id)
		}
	}
}

func setProjectDataTrash(data *ProjectData, trashed bool, mtime int) {
	data.Assets[0].Trashed, data.Assets[0].MTime = trashed, mtime
	data.Collections[0].Trashed, data.Collections[0].MTime = trashed, mtime
	data.AssetCheckpoints[0].Trashed, data.AssetCheckpoints[0].MTime = trashed, mtime
	data.Templates[0].Trashed, data.Templates[0].MTime = trashed, mtime
}

func trashedProjectData(t *testing.T, tx *sqlx.Tx) ProjectData {
	t.Helper()
	var asset models.Asset
	var collection models.Collection
	var checkpoint models.Checkpoint
	var template models.Template
	if err := tx.Get(&asset, "SELECT * FROM asset WHERE id = 'asset'"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Get(&collection, "SELECT * FROM collection WHERE id = 'collection'"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Get(&checkpoint, "SELECT * FROM asset_checkpoint WHERE id = 'checkpoint'"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Get(&template, "SELECT * FROM template WHERE id = 'template'"); err != nil {
		t.Fatal(err)
	}
	asset.MTime, asset.Trashed = 2, true
	collection.MTime, collection.Trashed = 2, true
	checkpoint.MTime, checkpoint.Trashed = 2, true
	template.MTime, template.Trashed = 2, true
	return ProjectData{
		Assets:           []models.Asset{asset},
		Collections:      []models.Collection{collection},
		AssetCheckpoints: []models.Checkpoint{checkpoint},
		Templates:        []models.Template{template},
	}
}

func assertTrashState(t *testing.T, tx *sqlx.Tx, expected bool) {
	t.Helper()
	for _, table := range []string{"asset", "collection", "asset_checkpoint", "template"} {
		var trashed bool
		if err := tx.Get(&trashed, "SELECT trashed FROM "+table+" WHERE id = ?", map[string]string{
			"asset": "asset", "collection": "collection", "asset_checkpoint": "checkpoint", "template": "template",
		}[table]); err != nil {
			t.Fatal(err)
		}
		if trashed != expected {
			t.Fatalf("expected %s trashed=%t", table, expected)
		}
	}
}

func containsTrashedAsset(items []models.Asset, id string) bool {
	for _, item := range items {
		if item.Id == id && item.Trashed {
			return true
		}
	}
	return false
}

func containsTrashedCollection(items []models.Collection, id string) bool {
	for _, item := range items {
		if item.Id == id && item.Trashed {
			return true
		}
	}
	return false
}

func containsTrashedCheckpoint(items []models.Checkpoint, id string) bool {
	for _, item := range items {
		if item.Id == id && item.Trashed {
			return true
		}
	}
	return false
}

func containsTrashedTemplate(items []models.Template, id string) bool {
	for _, item := range items {
		if item.Id == id && item.Trashed {
			return true
		}
	}
	return false
}
