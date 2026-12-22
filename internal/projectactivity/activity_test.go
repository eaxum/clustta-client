package projectactivity

import (
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

func activityTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	db.MustExec(`
    CREATE TABLE config(name TEXT PRIMARY KEY,value TEXT,mtime INTEGER);
    INSERT INTO config VALUES('version','2.4',1);
    CREATE TABLE "user"(id TEXT PRIMARY KEY,first_name TEXT,last_name TEXT,username TEXT);
    INSERT INTO "user" VALUES('author','Ada','Smith','ada');
    CREATE TABLE asset(id TEXT PRIMARY KEY,name TEXT,assignee_id TEXT,trashed BOOLEAN);
    INSERT INTO asset VALUES('asset','Shot','assigned',0),('hidden','Hidden','other',0);
    CREATE TABLE asset_checkpoint(id TEXT PRIMARY KEY,created_at TEXT,author_id TEXT,asset_id TEXT,group_id TEXT,version_number INTEGER,trashed BOOLEAN);
    INSERT INTO asset_checkpoint VALUES('cp1','2026-01-01T00:00:00Z','author','asset','batch',1,1),('cp2','2026-01-02T00:00:00Z','author','hidden','batch',1,0);
    CREATE TABLE collection(id TEXT PRIMARY KEY,name TEXT,trashed BOOLEAN);
    CREATE TABLE collection_assignee(collection_id TEXT,assignee_id TEXT);
    `)
	return db
}

func TestBackfillAndActivityRead(t *testing.T) {
	db := activityTestDB(t)
	tx := db.MustBegin()
	if err := Prepare(tx, true); err != nil {
		t.Fatal(err)
	}
	if err := Prepare(tx, true); err != nil {
		t.Fatal(err)
	}
	if err := RecordCheckpoint(tx, "cp1"); err != nil {
		t.Fatal(err)
	}
	if err := Append(tx, Event{ActorID: "actor", ActorName: "Actor", Kind: "asset.updated", TargetType: "asset", TargetID: "asset", Summary: "assigned Shot"}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	tx = db.MustBegin()
	defer tx.Rollback()
	admin := Scope{ProjectID: "project", Subject: "admin", Admin: true}
	page, err := Read(tx, admin, Query{Limit: 1})
	if err != nil || len(page.Items) != 1 || page.NextCursor == "" {
		t.Fatalf("admin page: %+v %v", page, err)
	}
	next, err := Read(tx, admin, Query{Limit: 2, Cursor: page.NextCursor})
	if err != nil || len(next.Items) != 2 || next.Items[1].ID != "checkpoint:cp1" || !next.Items[1].Backfilled || next.Items[1].ActorName != "Ada Smith" || next.Items[1].GroupID != "batch" || next.Items[1].CheckpointVersion != 1 {
		t.Fatalf("backfilled page: %+v %v", next, err)
	}
	groups, err := Read(tx, admin, Query{Mode: "actors"})
	if err != nil || len(groups.Groups) != 2 || groups.Groups[1].Count != 2 {
		t.Fatalf("groups: %+v %v", groups, err)
	}
	restricted := Scope{ProjectID: "project", Subject: "assigned", Assets: "[\"asset\",\"hidden\"]", Collections: "[]", Subscriptions: "[]", ViewCheckpoint: true}
	member, err := Read(tx, restricted, Query{})
	if err != nil || len(member.Items) != 2 {
		t.Fatalf("assigned activity: %+v %v", member, err)
	}
	restricted.Subscriptions = "[\"hidden\"]"
	member, err = Read(tx, restricted, Query{})
	if err != nil || len(member.Items) != 3 {
		t.Fatalf("subscribed activity: %+v %v", member, err)
	}

	restricted.ViewCheckpoint = false
	member, err = Read(tx, restricted, Query{})
	if err != nil || len(member.Items) != 1 {
		t.Fatalf("checkpoint visibility: %+v %v", member, err)
	}
	restricted.ViewCheckpoint = true
	first, err := Read(tx, restricted, Query{Limit: 1})
	if err != nil || first.NextCursor == "" {
		t.Fatalf("restricted cursor: %+v %v", first, err)
	}
	tx.MustExec("UPDATE asset SET assignee_id='other' WHERE id='asset'")
	if _, err := Read(tx, restricted, Query{Cursor: first.NextCursor}); err != ErrCursor {
		t.Fatalf("scope check: %v", err)
	}
	tx.MustExec("DELETE FROM asset_checkpoint WHERE id='cp1'")
	if err := Prepare(tx, true); err != nil {
		t.Fatal(err)
	}
	retained, err := Read(tx, admin, Query{})
	if err != nil || len(retained.Items) != 3 {
		t.Fatalf("historical checkpoint removed: %+v %v", retained, err)
	}
	var version string
	if err := tx.Get(&version, "SELECT value FROM config WHERE name='version'"); err != nil || version != "2.4" {
		t.Fatalf("schema changed: %s %v", version, err)
	}
}

func TestActivityRollback(t *testing.T) {
	db := activityTestDB(t)
	tx := db.MustBegin()
	if err := Prepare(tx, true); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	tx = db.MustBegin()
	if err := Append(tx, Event{ActorID: "author", Kind: "asset.updated", TargetType: "asset", TargetID: "asset", Summary: "changed"}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.Get(&count, "SELECT COUNT(*) FROM project_activity"); err != nil || count != 2 {
		t.Fatalf("rolled back activity count %d, err=%v", count, err)
	}
}

func fullAssetActivityTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	db.MustExec(`
    CREATE TABLE config(name TEXT PRIMARY KEY,value TEXT,mtime INTEGER);
    INSERT INTO config VALUES('version','2.4',1);
    CREATE TABLE "user"(id TEXT PRIMARY KEY,first_name TEXT,last_name TEXT,username TEXT);
    INSERT INTO "user" VALUES('u1','Alice','One','alice'),('u2','Bob','Two','bob'),('admin','Admin','User','admin');
    CREATE TABLE status(id TEXT PRIMARY KEY,name TEXT,short_name TEXT);
    INSERT INTO status VALUES('s1','Todo','TODO'),('s2','Done','DONE');
    CREATE TABLE asset_type(id TEXT PRIMARY KEY,name TEXT);
    INSERT INTO asset_type VALUES('t1','Model');
    CREATE TABLE collection(id TEXT PRIMARY KEY,name TEXT,collection_path TEXT,trashed BOOLEAN DEFAULT 0);
    INSERT INTO collection VALUES('c1','Props','/Props',0),('c2','Chars','/Chars',0);
    CREATE TABLE collection_assignee(collection_id TEXT,assignee_id TEXT);
    CREATE TABLE asset(
        id TEXT PRIMARY KEY,name TEXT,status_id TEXT,assignee_id TEXT,
        asset_type_id TEXT,collection_id TEXT,is_resource BOOLEAN DEFAULT 0,
        trashed BOOLEAN DEFAULT 0,description TEXT DEFAULT '',
        extension TEXT DEFAULT '.blend',is_link BOOLEAN DEFAULT 0,
        pointer TEXT DEFAULT '',preview_id TEXT DEFAULT ''
    );
    INSERT INTO asset(id,name,status_id,assignee_id,asset_type_id,collection_id)
        VALUES('a1','Hero','s1','','t1','c1');
    `)
	return db
}

func TestMultiFieldAssetTransitionsAndNoOp(t *testing.T) {
	db := fullAssetActivityTestDB(t)
	tx := db.MustBegin()
	defer tx.Rollback()
	if err := Prepare(tx, true); err != nil {
		t.Fatal(err)
	}

	// No-op update emits nothing.
	noop := CaptureAssetIDs(tx, []string{"a1"})
	if _, err := RecordActivity(tx, "admin", "Admin User", noop); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.Get(&count, "SELECT COUNT(*) FROM project_activity"); err != nil || count != 0 {
		t.Fatalf("expected 0 events for no-op, got %d (%v)", count, err)
	}

	// Multi-field update emits separate typed events.
	before := CaptureAssetIDs(tx, []string{"a1"})
	if err := before.Err(); err != nil {
		t.Fatal(err)
	}
	tx.MustExec("UPDATE asset SET name='HeroV2', status_id='s2', assignee_id='u1' WHERE id='a1'")
	events, err := RecordActivity(tx, "admin", "Admin User", before)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 {
		t.Fatalf("expected 3 typed events, got %+v", events)
	}
	if events[0].Kind != StatusChangedEvent || events[0].PreviousStatusID != "s1" || events[0].StatusID != "s2" || events[0].AssigneeID != "" {
		t.Fatalf("unexpected status event: %+v", events[0])
	}
	if events[1].Kind != AssetAssignedEvent || events[1].PreviousAssigneeID != "" || events[1].AssigneeID != "u1" || events[1].StatusID != "" {
		t.Fatalf("unexpected assigned event: %+v", events[1])
	}
	if events[2].Kind != AssetUpdatedEvent || events[2].AssigneeID != "" || events[2].StatusID != "" {
		t.Fatalf("unexpected metadata event: %+v", events[2])
	}

	// Reassign, trash, restore, unassign, delete.
	before = CaptureAssetIDs(tx, []string{"a1"})
	tx.MustExec("UPDATE asset SET assignee_id='u2', trashed=1 WHERE id='a1'")
	events, err = RecordActivity(tx, "admin", "Admin User", before)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Kind != AssetReassignedEvent || events[1].Kind != AssetTrashedEvent {
		t.Fatalf("expected reassign + trash, got %+v", events)
	}

	before = CaptureAssetIDs(tx, []string{"a1"})
	tx.MustExec("UPDATE asset SET assignee_id='', trashed=0 WHERE id='a1'")
	events, err = RecordActivity(tx, "admin", "Admin User", before)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Kind != AssetUnassignedEvent || events[1].Kind != AssetRestoredEvent {
		t.Fatalf("expected unassign + restore, got %+v", events)
	}

	before = CaptureAssetIDs(tx, []string{"a1"})
	tx.MustExec("DELETE FROM asset WHERE id='a1'")
	events, err = RecordActivity(tx, "admin", "Admin User", before)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Kind != AssetDeletedEvent {
		t.Fatalf("expected deleted event, got %+v", events)
	}

	// Creation with assignee emits asset.created and asset.assigned.
	before = CaptureAssetIDs(tx, []string{"a2"})
	tx.MustExec("INSERT INTO asset(id,name,status_id,assignee_id,asset_type_id,collection_id) VALUES('a2','Prop','s1','u1','t1','c1')")
	events, err = RecordActivity(tx, "admin", "Admin User", before)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Kind != AssetCreatedEvent || events[1].Kind != AssetAssignedEvent {
		t.Fatalf("expected create + assign, got %+v", events)
	}
}

func TestEqualTimestampsDuplicateActorNamesAndSearchPagination(t *testing.T) {
	db := fullAssetActivityTestDB(t)
	tx := db.MustBegin()
	defer tx.Rollback()
	if err := Prepare(tx, true); err != nil {
		t.Fatal(err)
	}
	sameTime := "2026-06-01T12:00:00.000Z"
	inputs := []Event{
		{ID: "e1", CreatedAt: sameTime, ActorID: "actor-a", ActorName: "Sam Lee", Kind: AssetUpdatedEvent, TargetType: "asset", TargetID: "a1", Summary: "updated Hero alpha"},
		{ID: "e2", CreatedAt: sameTime, ActorID: "actor-b", ActorName: "Sam Lee", Kind: AssetUpdatedEvent, TargetType: "asset", TargetID: "a1", Summary: "updated Hero beta"},
		{ID: "e3", CreatedAt: sameTime, ActorID: "actor-a", ActorName: "Sam Lee", Kind: AssetUpdatedEvent, TargetType: "asset", TargetID: "a1", Summary: "updated Hero gamma"},
		{ID: "e4", CreatedAt: sameTime, ActorID: "actor-c", ActorName: "Other", Kind: AssetUpdatedEvent, TargetType: "asset", TargetID: "a1", Summary: "renamed unrelated"},
	}
	for _, ev := range inputs {
		if err := Insert(tx, ev); err != nil {
			t.Fatal(err)
		}
	}

	admin := Scope{ProjectID: "project", Subject: "admin", Admin: true}
	var seenEvents []string
	cursor := ""
	for {
		page, err := Read(tx, admin, Query{Mode: "events", Search: "hero", Cursor: cursor, Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range page.Items {
			seenEvents = append(seenEvents, item.ID)
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if len(seenEvents) != 3 || seenEvents[0] != "e3" || seenEvents[1] != "e2" || seenEvents[2] != "e1" {
		t.Fatalf("unexpected event pagination order: %v", seenEvents)
	}

	var seenActors []string
	cursor = ""
	for {
		page, err := Read(tx, admin, Query{Mode: "actors", Search: "sam lee", Cursor: cursor, Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		for _, group := range page.Groups {
			seenActors = append(seenActors, group.ActorID)
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if len(seenActors) != 2 || seenActors[0] != "actor-a" || seenActors[1] != "actor-b" {
		t.Fatalf("unexpected actor pagination order for duplicate names: %v", seenActors)
	}
}

func TestCollectionAndDeletedAssetVisibility(t *testing.T) {
	db := fullAssetActivityTestDB(t)
	tx := db.MustBegin()
	defer tx.Rollback()
	if err := Prepare(tx, true); err != nil {
		t.Fatal(err)
	}

	// Collection assign and unassign.
	colSnap, err := CaptureCollections(tx, []string{"c1", "c2"})
	if err != nil {
		t.Fatal(err)
	}
	tx.MustExec("INSERT INTO collection_assignee(collection_id,assignee_id) VALUES('c1','u1'),('c2','u2')")
	if err := colSnap.Record(tx, "admin", "Admin User"); err != nil {
		t.Fatal(err)
	}
	colSnap, err = CaptureCollections(tx, []string{"c2"})
	if err != nil {
		t.Fatal(err)
	}
	tx.MustExec("DELETE FROM collection_assignee WHERE collection_id='c2' AND assignee_id='u2'")
	if err := colSnap.Record(tx, "admin", "Admin User"); err != nil {
		t.Fatal(err)
	}

	// Deleted and trashed asset events.
	tx.MustExec("INSERT INTO asset(id,name,status_id,assignee_id,asset_type_id,collection_id,trashed) VALUES('a-del','Gone','s1','u1','t1','c1',1)")
	if err := Append(tx, Event{ID: "del-ev", ActorID: "admin", ActorName: "Admin User", Kind: AssetDeletedEvent, TargetType: "asset", TargetID: "a-missing", Summary: "deleted Missing"}); err != nil {
		t.Fatal(err)
	}
	if err := Append(tx, Event{ID: "trash-ev", ActorID: "admin", ActorName: "Admin User", Kind: AssetTrashedEvent, TargetType: "asset", TargetID: "a-del", Summary: "moved Gone to trash"}); err != nil {
		t.Fatal(err)
	}

	admin := Scope{ProjectID: "project", Subject: "admin", Admin: true}
	adminPage, err := Read(tx, admin, Query{})
	if err != nil || len(adminPage.Items) != 5 {
		t.Fatalf("admin should see all 5 events, got %+v (%v)", adminPage.Items, err)
	}

	u1 := Scope{ProjectID: "project", Subject: "u1", Assets: `["a-del","a-missing"]`, Collections: `["c1","c2"]`, Subscriptions: `[]`}
	u1Page, err := Read(tx, u1, Query{})
	if err != nil {
		t.Fatal(err)
	}
	if len(u1Page.Items) != 1 || u1Page.Items[0].TargetType != "collection" || u1Page.Items[0].TargetID != "c1" || u1Page.Items[0].Kind != "collection.assigned" {
		t.Fatalf("u1 should only see assigned collection c1, got %+v", u1Page.Items)
	}

	tx.MustExec("UPDATE collection SET trashed=1 WHERE id='c1'")
	u1AfterTrash, err := Read(tx, u1, Query{})
	if err != nil || len(u1AfterTrash.Items) != 0 {
		t.Fatalf("u1 should not see trashed collection, got %+v (%v)", u1AfterTrash.Items, err)
	}

	u2 := Scope{ProjectID: "project", Subject: "u2", Assets: `[]`, Collections: `["c1","c2"]`, Subscriptions: `[]`}
	u2Page, err := Read(tx, u2, Query{})
	if err != nil || len(u2Page.Items) != 0 {
		t.Fatalf("unassigned u2 should see no collection events, got %+v (%v)", u2Page.Items, err)
	}
}

func TestPrepareUpgradesLegacyActivityColumns(t *testing.T) {
	db := activityTestDB(t)
	db.MustExec(`CREATE TABLE project_activity (
		seq INTEGER PRIMARY KEY AUTOINCREMENT,
		id TEXT NOT NULL UNIQUE,
		created_at TEXT NOT NULL,
		actor_id TEXT NOT NULL,
		actor_name TEXT NOT NULL,
		kind TEXT NOT NULL,
		target_type TEXT NOT NULL,
		target_id TEXT NOT NULL,
		checkpoint_id TEXT NOT NULL DEFAULT '',
		group_id TEXT NOT NULL DEFAULT '',
		summary TEXT NOT NULL,
		backfilled BOOLEAN NOT NULL DEFAULT 0,
		previous_assignee_id TEXT NOT NULL DEFAULT '',
		assignee_id TEXT NOT NULL DEFAULT ''
	)`)

	tx := db.MustBegin()
	defer tx.Rollback()
	if err := Prepare(tx, true); err != nil {
		t.Fatalf("Prepare on legacy schema failed: %v", err)
	}
	if err := Prepare(tx, true); err != nil {
		t.Fatalf("2nd Prepare on upgraded schema failed: %v", err)
	}

	var count int
	if err := tx.Get(&count, "SELECT COUNT(*) FROM project_activity"); err != nil || count != 2 {
		t.Fatalf("expected 2 backfilled rows after upgrade, got %d (%v)", count, err)
	}
}
