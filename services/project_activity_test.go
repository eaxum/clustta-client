package services

import (
	"clustta/internal/projectactivity"
	"clustta/internal/repository"
	"clustta/internal/utils"
	"path/filepath"
	"testing"
	"time"
)

func TestProjectActivityCacheIsAccountScoped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "activity.clst")
	db, err := utils.OpenDb(path)
	if err != nil {
		t.Fatal(err)
	}
	db.MustExec(repository.ProjectSchema)
	db.MustExec(`INSERT INTO config(name,value,mtime) VALUES('project_id','project',1),('version','2.4',1),('remote','https://example.test/project',1);
    INSERT INTO role(id,mtime,name) VALUES('admin-role',1,'admin');
    INSERT INTO user(id,mtime,added_at,first_name,last_name,username,email,role_id)
        VALUES('account',1,1,'Test','User','test','test@example.test','admin-role');`)
	db.Close()
	now := time.Now().UTC()
	page := projectactivity.Page{ProjectID: "project", Items: []projectactivity.Event{{ID: "checkpoint:one", CreatedAt: "2026-12-01T00:00:00.000Z", ActorID: "author", ActorName: "Author", Kind: "checkpoint.created", TargetType: "asset", TargetID: "asset", CheckpointID: "one", Summary: "created checkpoint v1", CheckpointVersion: 1}}}
	if err := replaceActivityCache(path, "account", page, now); err != nil {
		t.Fatal(err)
	}
	cached, err := readLocalActivity(path, "account", projectactivity.Query{}, true)
	if err != nil || !cached.Cached || len(cached.Items) != 1 || cached.Items[0].ID != "checkpoint:one" {
		t.Fatalf("cache %+v: %v", cached, err)
	}
	if err := clearForeignActivityCache(path, "other"); err != nil {
		t.Fatal(err)
	}
	if _, err := readLocalActivity(path, "account", projectactivity.Query{}, true); err == nil {
		t.Fatal("prior account cache remained readable")
	}
	db, err = utils.OpenDb(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.Get(&count, "SELECT COUNT(*) FROM project_activity"); err != nil || count != 0 {
		t.Fatalf("cache remained: %d %v", count, err)
	}
}

func TestProjectActivityCacheInvalidatedByRoleChangeAndRevocation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "activity-role.clst")
	db, err := utils.OpenDb(path)
	if err != nil {
		t.Fatal(err)
	}
	db.MustExec(repository.ProjectSchema)
	db.MustExec(`INSERT INTO config(name,value,mtime) VALUES('project_id','project',1),('version','2.4',1),('remote','https://example.test/project',1);
    INSERT INTO role(id,mtime,name,view_checkpoint) VALUES('member-role',1,'member',1);
    INSERT INTO user(id,mtime,added_at,first_name,last_name,username,email,role_id)
        VALUES('account',1,1,'Test','User','test','test@example.test','member-role');`)
	db.Close()

	now := time.Now().UTC()
	page := projectactivity.Page{
		ProjectID: "project",
		Items:     []projectactivity.Event{{ID: "ev-1", CreatedAt: "2026-12-01T00:00:00.000Z", ActorID: "author", ActorName: "Author", Kind: "asset.updated", TargetType: "asset", TargetID: "asset", Summary: "updated Shot"}},
	}
	if err := replaceActivityCache(path, "account", page, now); err != nil {
		t.Fatal(err)
	}
	if _, err := readLocalActivity(path, "account", projectactivity.Query{}, true); err != nil {
		t.Fatalf("expected valid cache before role change: %v", err)
	}

	// Changing the user's role invalidates cached offline reads.
	db, err = utils.OpenDb(path)
	if err != nil {
		t.Fatal(err)
	}
	db.MustExec("UPDATE role SET view_checkpoint=0 WHERE id='member-role'")
	db.Close()
	if _, err := readLocalActivity(path, "account", projectactivity.Query{}, true); err == nil {
		t.Fatal("expected role change to invalidate cached activity")
	}

	// Re-cache and verify clearActivityCache removes all cached rows on revocation.
	if err := replaceActivityCache(path, "account", page, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := clearActivityCache(path); err != nil {
		t.Fatal(err)
	}
	db, err = utils.OpenDb(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.Get(&count, "SELECT COUNT(*) FROM project_activity"); err != nil || count != 0 {
		t.Fatalf("expected 0 cached rows after revocation clear, got %d (%v)", count, err)
	}
}

func TestProjectActivityLocalOnlyRecordingAndRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local.clst")
	db, err := utils.OpenDb(path)
	if err != nil {
		t.Fatal(err)
	}
	db.MustExec(repository.ProjectSchema)
	db.MustExec(`INSERT INTO config(name,value,mtime) VALUES('project_id','local-proj',1),('version','2.4',1),('remote','',1);
    INSERT INTO role(id,mtime,name,view_checkpoint) VALUES('admin-role',1,'admin',1);
    INSERT INTO user(id,mtime,added_at,first_name,last_name,username,email,role_id)
        VALUES('admin',1,1,'Ada','Admin','ada','ada@example.test','admin-role');
    INSERT INTO status(id,mtime,name,short_name,color) VALUES('todo',1,'Todo','TODO','#ccc'),('done',1,'Done','DONE','#0f0');
    INSERT INTO asset_type(id,mtime,name,icon) VALUES('type1',1,'Model','cube');
    INSERT INTO collection_type(id,mtime,name,icon) VALUES('ctype1',1,'Folder','folder');
    INSERT INTO collection(id,created_at,mtime,name,collection_path,collection_type_id,parent_id,trashed)
        VALUES('col1','2026-12-01T00:00:00Z',1,'Props','/Props','ctype1','',0);
    INSERT INTO asset(id,created_at,mtime,name,status_id,assignee_id,asset_type_id,collection_id,is_resource,trashed,extension)
        VALUES('asset1','2026-12-01T00:00:00Z',1,'Chair','todo','','type1','col1',0,0,'.blend');`)
	tx := db.MustBegin()
	if err := projectactivity.Prepare(tx, true); err != nil {
		tx.Rollback()
		db.Close()
		t.Fatal(err)
	}
	// Asset status + assignment change.
	assetSnap := projectactivity.CaptureAssetIDs(tx, []string{"asset1"})
	tx.MustExec("UPDATE asset SET status_id='done', assignee_id='admin' WHERE id='asset1'")
	if _, err := projectactivity.RecordActivity(tx, "admin", "", assetSnap); err != nil {
		tx.Rollback()
		db.Close()
		t.Fatal(err)
	}
	// Collection assignment.
	colSnap, err := projectactivity.CaptureCollections(tx, []string{"col1"})
	if err != nil {
		tx.Rollback()
		db.Close()
		t.Fatal(err)
	}
	tx.MustExec("INSERT INTO collection_assignee(id,mtime,collection_id,assignee_id) VALUES('ca1',1,'col1','admin')")
	if err := colSnap.Record(tx, "admin", ""); err != nil {
		tx.Rollback()
		db.Close()
		t.Fatal(err)
	}
	// Checkpoint creation.
	tx.MustExec(`INSERT INTO asset_checkpoint(id,created_at,mtime,asset_id,xxhash_checksum,time_modified,file_size,chunks,author_id,version_number,comment,group_id,trashed)
        VALUES('cp1','2026-12-01T10:00:00Z',1,'asset1','abc',1,10,'[]','admin',1,'init','g1',0)`)
	if err := projectactivity.RecordCheckpoint(tx, "cp1"); err != nil {
		tx.Rollback()
		db.Close()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()

	page, err := readLocalActivity(path, "admin", projectactivity.Query{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if page.Cached || page.ProjectID != "local-proj" || len(page.Items) != 4 {
		t.Fatalf("unexpected local activity page: %+v", page)
	}
	kinds := map[string]bool{}
	for _, item := range page.Items {
		kinds[item.Kind] = true
	}
	for _, expected := range []string{"status.changed", "asset.assigned", "collection.assigned", "checkpoint.created"} {
		if !kinds[expected] {
			t.Fatalf("missing expected kind %s in %+v", expected, page.Items)
		}
	}
}
