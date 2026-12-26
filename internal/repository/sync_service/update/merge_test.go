package update

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"clustta/internal/repository"
	pb "clustta/internal/repository/repositorypb"
	"clustta/internal/utils"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"google.golang.org/protobuf/proto"
)

func openMergeTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(repository.ProjectSchema); err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('project_id', 'proj-1', 1, 1)`)
	db.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('working_dir', '/tmp/work', 1, 1)`)
	db.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('last_sync_time', '1234', 1, 1)`)
	db.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('sync_token', 'tok-0', 1, 1)`)
	return db
}

func TestApplySnapshotReplayConflictAndVisibility(t *testing.T) {
	db := openMergeTestDB(t)
	ctx := context.Background()

	roleAdmin := &pb.Role{Id: "r-admin", Mtime: 10, Name: "admin", ViewAsset: true, ViewCollection: true, ManageStatuses: true}
	roleRestricted := &pb.Role{Id: "r-artist", Mtime: 10, Name: "artist", ViewAsset: false, ViewCollection: false}
	user := &pb.User{Id: "u-1", Mtime: 10, AddedAt: "2026-01-01", FirstName: "A", LastName: "B", Username: "ab", Email: "a@b.com", RoleId: "r-admin"}
	status1 := &pb.Status{Id: "s-1", Mtime: 10, Name: "WIP", ShortName: "WIP", Color: "#111111"}
	tag1 := &pb.Tag{Id: "t-1", Mtime: 10, Name: "hero"}
	colType := &pb.CollectionType{Id: "ct-1", Mtime: 10, Name: "Seq", Icon: "folder"}
	assetType := &pb.AssetType{Id: "at-1", Mtime: 10, Name: "Model", Icon: "box"}
	col1 := &pb.Collection{Id: "c-1", CreatedAt: "2026-01-01", Mtime: 10, Name: "Shot01", CollectionTypeId: "ct-1", ParentId: ""}
	asset1 := &pb.Asset{Id: "a-1", CreatedAt: "2026-01-01", Mtime: 10, Name: "Hero", Extension: ".blend", StatusId: "s-1", AssetTypeId: "at-1", CollectionId: "c-1"}
	asset2 := &pb.Asset{Id: "a-2", CreatedAt: "2026-01-01", Mtime: 10, Name: "Prop", Extension: ".blend", StatusId: "s-1", AssetTypeId: "at-1", CollectionId: "c-1"}

	snap1 := &pb.ReplicaChangesResponse{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		VisibilitySubject: "u-1",
		SyncToken:         "tok-1",
		Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_SNAPSHOT,
		CompleteScopes:    []string{"asset"},
		Data: &pb.ProjectData{
			Roles:           []*pb.Role{roleAdmin, roleRestricted},
			Users:           []*pb.User{user},
			Statuses:        []*pb.Status{status1},
			Tags:            []*pb.Tag{tag1},
			CollectionTypes: []*pb.CollectionType{colType},
			AssetTypes:      []*pb.AssetType{assetType},
			Collections:     []*pb.Collection{col1},
			Assets:          []*pb.Asset{asset1, asset2},
		},
		VisibleEntities: []*pb.ReplicaEntityKey{
			{Scope: "asset", Id: "a-1"},
			{Scope: "asset", Id: "a-2"},
		},
		EffectiveRole: roleAdmin,
	}

	tx := db.MustBegin()
	res1, err := ApplyChanges(ctx, tx, "u-1", "proj-1", snap1, ExpectedMarker{Check: true, SyncToken: "tok-0", Generation: 0})
	if err != nil {
		t.Fatalf("first apply failed: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if !res1.Applied || res1.Conflicts != 0 || res1.Deferred {
		t.Fatalf("unexpected first result: %+v", res1)
	}

	// Replay is idempotent and preserves last_sync_time.
	tx = db.MustBegin()
	resReplay, err := ApplyChanges(ctx, tx, "u-1", "proj-1", snap1, ExpectedMarker{Check: true, SyncToken: "tok-1", Generation: res1.Generation})
	if err != nil {
		t.Fatalf("replay failed: %v", err)
	}
	tx.Commit()
	if resReplay.Applied {
		t.Fatalf("expected idempotent replay with Applied=false, got %+v", resReplay)
	}
	var lastSync string
	db.Get(&lastSync, "SELECT value FROM config WHERE name = 'last_sync_time'")
	if lastSync != "1234" {
		t.Fatalf("last_sync_time mutated: %s", lastSync)
	}

	// Make a same-second local dirty edit on a-1, then send remote change on a-1 and revoke a-2.
	db.MustExec("UPDATE asset SET name = 'HeroLocal', synced = 0 WHERE id = 'a-1'")
	// Also dirty user role locally to verify remote demotion overrides it.
	db.MustExec("UPDATE user SET synced = 0 WHERE id = 'u-1'")

	asset1Remote := &pb.Asset{Id: "a-1", CreatedAt: "2026-01-01", Mtime: 10, Name: "HeroRemote", Extension: ".blend", StatusId: "s-1", AssetTypeId: "at-1", CollectionId: "c-1"}
	userDemoted := &pb.User{Id: "u-1", Mtime: 11, AddedAt: "2026-01-01", FirstName: "A", LastName: "B", Username: "ab", Email: "a@b.com", RoleId: "r-artist"}
	snap2 := &pb.ReplicaChangesResponse{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		VisibilitySubject: "u-1",
		SyncToken:         "tok-2",
		Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_SNAPSHOT,
		CompleteScopes:    []string{"asset"},
		Data: &pb.ProjectData{
			Roles:           []*pb.Role{roleAdmin, roleRestricted},
			Users:           []*pb.User{userDemoted},
			Statuses:        []*pb.Status{status1},
			Tags:            []*pb.Tag{tag1},
			CollectionTypes: []*pb.CollectionType{colType},
			AssetTypes:      []*pb.AssetType{assetType},
			Collections:     []*pb.Collection{col1},
			Assets:          []*pb.Asset{asset1Remote},
		},
		VisibleEntities: []*pb.ReplicaEntityKey{
			{Scope: "asset", Id: "a-1"},
		},
		EffectiveRole: roleRestricted,
	}

	tx = db.MustBegin()
	res2, err := ApplyChanges(ctx, tx, "u-1", "proj-1", snap2, ExpectedMarker{Check: true, SyncToken: "tok-1", Generation: resReplay.Generation})
	if err != nil {
		t.Fatalf("second apply failed: %v", err)
	}
	tx.Commit()
	if res2.Conflicts != 1 || !res2.Deferred {
		t.Fatalf("expected 1 conflict & deferred=true, got %+v", res2)
	}

	var localName string
	db.Get(&localName, "SELECT name FROM asset WHERE id = 'a-1'")
	if localName != "HeroLocal" {
		t.Fatalf("local unsynced edit overwritten: %s", localName)
	}
	var userRole string
	db.Get(&userRole, "SELECT role_id FROM user WHERE id = 'u-1'")
	if userRole != "r-artist" {
		t.Fatalf("expected remote role demotion to override dirty user row, got %s", userRole)
	}
	// Clean revoked a-2 must be deleted WITHOUT leaking an unsynced tomb.
	var a2Count, a2TombCount int
	db.Get(&a2Count, "SELECT COUNT(*) FROM asset WHERE id = 'a-2'")
	db.Get(&a2TombCount, "SELECT COUNT(*) FROM tomb WHERE id = 'a-2'")
	if a2Count != 0 || a2TombCount != 0 {
		t.Fatalf("expected revoked clean asset deleted with no tomb, got asset=%d tomb=%d", a2Count, a2TombCount)
	}
	// Stale generation is rejected.
	tx = db.MustBegin()
	_, err = ApplyChanges(ctx, tx, "u-1", "proj-1", snap2, ExpectedMarker{Check: true, SyncToken: "tok-2", Generation: resReplay.Generation})
	tx.Rollback()
	if !errors.Is(err, ErrStaleReplica) {
		t.Fatalf("expected ErrStaleReplica, got %v", err)
	}
}

func TestApplySnapshotHandlesAssetDependencySelectors(t *testing.T) {
	db := openMergeTestDB(t)
	ctx := context.Background()

	role := &pb.Role{Id: "r-1", Mtime: 1, Name: "admin", ViewAsset: true, ViewCollection: true, ViewCheckpoint: true}
	user := &pb.User{Id: "u-1", Mtime: 1, AddedAt: "2026-01-01", FirstName: "A", LastName: "B", Username: "ab", Email: "a@b.com", RoleId: "r-1"}
	status := &pb.Status{Id: "s-1", Mtime: 1, Name: "WIP", ShortName: "WIP", Color: "#111111"}
	tag := &pb.Tag{Id: "t-1", Mtime: 1, Name: "approved"}
	depType := &pb.DependencyType{Id: "dt-1", Mtime: 1, Name: "ref"}
	ct := &pb.CollectionType{Id: "ct-1", Mtime: 1, Name: "Seq", Icon: "folder"}
	at := &pb.AssetType{Id: "at-1", Mtime: 1, Name: "Model", Icon: "box"}
	col := &pb.Collection{Id: "c-1", CreatedAt: "2026-01-01", Mtime: 1, Name: "Shot01", CollectionTypeId: "ct-1"}
	a1 := &pb.Asset{Id: "a-1", CreatedAt: "2026-01-01", Mtime: 1, Name: "Shot", Extension: ".blend", StatusId: "s-1", AssetTypeId: "at-1", CollectionId: "c-1"}
	a2 := &pb.Asset{Id: "a-2", CreatedAt: "2026-01-01", Mtime: 1, Name: "Hero", Extension: ".blend", StatusId: "s-1", AssetTypeId: "at-1", CollectionId: "c-1"}
	a3 := &pb.Asset{Id: "a-3", CreatedAt: "2026-01-01", Mtime: 1, Name: "Prop", Extension: ".blend", StatusId: "s-1", AssetTypeId: "at-1", CollectionId: "c-1"}
	cp := &pb.Checkpoint{Id: "cp-1", CreatedAt: "2026-01-01", Mtime: 1, AssetId: "a-2", XxhashChecksum: "x", TimeModified: 1, FileSize: 1, Chunks: "c", AuthorUid: "u-1"}
	cpTag := &pb.AssetCheckpointTag{Id: "act-1", Mtime: 1, AssetId: "a-3", TagId: "t-1", CheckpointId: "cp-2"}
	cp2 := &pb.Checkpoint{Id: "cp-2", CreatedAt: "2026-01-01", Mtime: 1, AssetId: "a-3", XxhashChecksum: "y", TimeModified: 1, FileSize: 1, Chunks: "c", AuthorUid: "u-1"}

	deps := []*pb.AssetDependency{
		{Id: "d-float", Mtime: 1, AssetId: "a-1", DependencyId: "a-2", DependencyTypeId: "dt-1", ResolutionMode: "floating"},
		{Id: "d-pin", Mtime: 1, AssetId: "a-2", DependencyId: "a-3", DependencyTypeId: "dt-1", ResolutionMode: "pinned", CheckpointId: "cp-2"},
		{Id: "d-tag", Mtime: 1, AssetId: "a-1", DependencyId: "a-3", DependencyTypeId: "dt-1", ResolutionMode: "tagged", AssetCheckpointTagId: "act-1"},
	}

	snap := &pb.ReplicaChangesResponse{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		VisibilitySubject: "u-1",
		SyncToken:         "tok-1",
		Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_SNAPSHOT,
		Data: &pb.ProjectData{
			Roles:               []*pb.Role{role},
			Users:               []*pb.User{user},
			Statuses:            []*pb.Status{status},
			Tags:                []*pb.Tag{tag},
			DependencyTypes:     []*pb.DependencyType{depType},
			CollectionTypes:     []*pb.CollectionType{ct},
			AssetTypes:          []*pb.AssetType{at},
			Collections:         []*pb.Collection{col},
			Assets:              []*pb.Asset{a1, a2, a3},
			AssetCheckpoints:    []*pb.Checkpoint{cp, cp2},
			AssetCheckpointTags: []*pb.AssetCheckpointTag{cpTag},
			AssetDependencies:   deps,
		},
		EffectiveRole: role,
	}

	tx := db.MustBegin()
	if _, err := ApplyChanges(ctx, tx, "u-1", "proj-1", snap, ExpectedMarker{Check: true, SyncToken: "tok-0", Generation: 0}); err != nil {
		t.Fatalf("ApplyChanges failed on asset_dependency selectors: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := db.Get(&count, "SELECT COUNT(*) FROM asset_dependency"); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("expected 3 asset_dependency rows, got %d", count)
	}
	var nullCheck bool
	db.Get(&nullCheck, "SELECT checkpoint_id IS NULL AND asset_checkpoint_tag_id IS NULL FROM asset_dependency WHERE id = 'd-float'")
	if !nullCheck {
		t.Fatal("expected floating dependency selector columns to be SQL NULL")
	}
}

func TestSameSecondUpdateMarksRowDirty(t *testing.T) {
	db := openMergeTestDB(t)
	db.MustExec(`INSERT INTO status(id, mtime, name, short_name, color, synced) VALUES ('s-1', 100, 'WIP', 'WIP', '#111111', 1)`)
	db.MustExec(`UPDATE status SET name = 'Review', mtime = 100 WHERE id = 's-1'`)
	var synced bool
	if err := db.Get(&synced, "SELECT synced FROM status WHERE id = 's-1'"); err != nil {
		t.Fatal(err)
	}
	if synced {
		t.Fatal("expected same-second update on synced row to mark synced=0")
	}
	// Resetting synced=1 must not re-fire the trigger.
	db.MustExec(`UPDATE status SET synced = 1 WHERE id = 's-1'`)
	if err := db.Get(&synced, "SELECT synced FROM status WHERE id = 's-1'"); err != nil {
		t.Fatal(err)
	}
	if !synced {
		t.Fatal("expected setting synced=1 to remain clean")
	}
}

func TestApplySnapshotFirstSnapshotComparisonAndSettingsReplay(t *testing.T) {
	db := openMergeTestDB(t)
	ctx := context.Background()
	role := &pb.Role{Id: "r-1", Mtime: 1, Name: "admin", ViewAsset: true, ViewCollection: true, ManageStatuses: true}
	user := &pb.User{Id: "u-1", Mtime: 1, AddedAt: "2026-01-01", FirstName: "A", LastName: "B", Username: "ab", Email: "a@b.com", RoleId: "r-1"}
	// Pre-seed two synced=1 rows with no replica_baseline: s-same matches remote, s-diff diverges.
	db.MustExec(`INSERT INTO status(id, mtime, name, short_name, color, synced) VALUES ('s-same', 10, 'WIP', 'WIP', '#111111', 1)`)
	db.MustExec(`INSERT INTO status(id, mtime, name, short_name, color, synced) VALUES ('s-diff', 10, 'LocalVal', 'LV', '#222222', 1)`)

	mtime := int64(10)
	snap := &pb.ReplicaChangesResponse{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		VisibilitySubject: "u-1",
		SyncToken:         "tok-1",
		Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_SNAPSHOT,
		Data: &pb.ProjectData{
			Roles: []*pb.Role{role},
			Users: []*pb.User{user},
			Statuses: []*pb.Status{
				{Id: "s-same", Mtime: 10, Name: "WIP", ShortName: "WIP", Color: "#111111"},
				{Id: "s-diff", Mtime: 10, Name: "RemoteVal", ShortName: "RV", Color: "#333333"},
			},
		},
		Settings: []*pb.ReplicaSetting{
			{Key: "project_icon", Value: []byte("star"), Mtime: &mtime},
		},
		EffectiveRole: role,
	}

	tx := db.MustBegin()
	res1, err := ApplyChanges(ctx, tx, "u-1", "proj-1", snap, ExpectedMarker{Check: true, SyncToken: "tok-0", Generation: 0})
	if err != nil {
		t.Fatalf("first apply failed: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if res1.Conflicts != 1 {
		t.Fatalf("expected 1 conflict for divergent unbaselined row, got %+v", res1)
	}
	var diffName string
	db.Get(&diffName, "SELECT name FROM status WHERE id = 's-diff'")
	if diffName != "LocalVal" {
		t.Fatalf("expected divergent local row preserved, got %q", diffName)
	}

	// Second apply with identical snapshot and settings must report Applied=false.
	tx = db.MustBegin()
	res2, err := ApplyChanges(ctx, tx, "u-1", "proj-1", snap, ExpectedMarker{Check: true, SyncToken: "tok-1", Generation: res1.Generation})
	if err != nil {
		t.Fatalf("second apply failed: %v", err)
	}
	tx.Commit()
	if res2.Applied {
		t.Fatalf("expected idempotent replay with full settings to have Applied=false, got %+v", res2)
	}
}

func TestApplySnapshotDefersChildrenOnUniqueCollisionAndTransitiveDescendants(t *testing.T) {
	db := openMergeTestDB(t)
	ctx := context.Background()
	role := &pb.Role{Id: "r-1", Mtime: 1, Name: "admin", ViewAsset: true, ViewCollection: true}
	user := &pb.User{Id: "u-1", Mtime: 1, AddedAt: "2026-01-01", FirstName: "A", LastName: "B", Username: "ab", Email: "a@b.com", RoleId: "r-1"}
	ct := &pb.CollectionType{Id: "ct-1", Mtime: 1, Name: "Seq", Icon: "folder"}
	at := &pb.AssetType{Id: "at-1", Mtime: 1, Name: "Model", Icon: "box"}
	st := &pb.Status{Id: "s-1", Mtime: 1, Name: "WIP", ShortName: "WIP", Color: "#111111"}
	// Pre-seed a conflicting local collection with same name at root.
	db.MustExec(`INSERT INTO collection_type(id, mtime, name, icon, synced) VALUES ('ct-1', 1, 'Seq', 'folder', 1)`)
	db.MustExec(`INSERT INTO collection(id, created_at, mtime, name, description, collection_type_id, parent_id, synced) VALUES ('c-local', '2026-01-01', 1, 'Shot01', '', 'ct-1', '', 0)`)

	snap := &pb.ReplicaChangesResponse{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		VisibilitySubject: "u-1",
		SyncToken:         "tok-1",
		Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_SNAPSHOT,
		Data: &pb.ProjectData{
			Roles:           []*pb.Role{role},
			Users:           []*pb.User{user},
			CollectionTypes: []*pb.CollectionType{ct},
			AssetTypes:      []*pb.AssetType{at},
			Statuses:        []*pb.Status{st},
			Collections: []*pb.Collection{
				{Id: "c-remote", CreatedAt: "2026-01-01", Mtime: 2, Name: "Shot01", CollectionTypeId: "ct-1", ParentId: ""},
				{Id: "c-child", CreatedAt: "2026-01-01", Mtime: 2, Name: "SubShot", CollectionTypeId: "ct-1", ParentId: "c-remote"},
			},
			Assets: []*pb.Asset{
				{Id: "a-child", CreatedAt: "2026-01-01", Mtime: 2, Name: "Hero", Extension: ".blend", StatusId: "s-1", AssetTypeId: "at-1", CollectionId: "c-child"},
			},
		},
		EffectiveRole: role,
	}

	tx := db.MustBegin()
	res, err := ApplyChanges(ctx, tx, "u-1", "proj-1", snap, ExpectedMarker{Check: true, SyncToken: "tok-0", Generation: 0})
	if err != nil {
		t.Fatalf("ApplyChanges failed on unique collision with children: %v", err)
	}
	tx.Commit()
	if !res.Deferred || res.Skipped < 3 {
		t.Fatalf("expected parent + child collection + asset to be skipped, got %+v", res)
	}
	var childCount int
	db.Get(&childCount, "SELECT COUNT(*) FROM asset WHERE id = 'a-child'")
	if childCount != 0 {
		t.Fatalf("expected asset under deferred collection not to be inserted")
	}

	// Verify transitive unsynced descendant check protects root collection.
	db.MustExec(`INSERT INTO collection(id, created_at, mtime, name, description, collection_type_id, parent_id, synced) VALUES ('c-root', '2026-01-01', 1, 'Root', '', 'ct-1', '', 1)`)
	db.MustExec(`INSERT INTO collection(id, created_at, mtime, name, description, collection_type_id, parent_id, synced) VALUES ('c-mid', '2026-01-01', 1, 'Mid', '', 'ct-1', 'c-root', 1)`)
	db.MustExec(`INSERT INTO collection(id, created_at, mtime, name, description, collection_type_id, parent_id, synced) VALUES ('c-leaf', '2026-01-01', 1, 'Leaf', '', 'ct-1', 'c-mid', 0)`)
	tx = db.MustBegin()
	hasDirty, err := hasUnsyncedDependents(tx, "collection", "c-root")
	tx.Rollback()
	if err != nil || !hasDirty {
		t.Fatalf("expected transitive unsynced descendant detected, got hasDirty=%v err=%v", hasDirty, err)
	}
}

func TestApplyChangesModesAndSafety(t *testing.T) {
	db := openMergeTestDB(t)
	ctx := context.Background()

	role := &pb.Role{Id: "r-admin", Mtime: 10, Name: "admin", ViewAsset: true, ViewCollection: true, ManageStatuses: true}
	user := &pb.User{Id: "u-1", Mtime: 10, AddedAt: "2026-01-01", FirstName: "A", LastName: "B", Username: "ab", Email: "a@b.com", RoleId: "r-admin"}
	status := &pb.Status{Id: "s-1", Mtime: 10, Name: "WIP", ShortName: "WIP", Color: "#111111"}
	tag := &pb.Tag{Id: "t-1", Mtime: 10, Name: "hero"}
	colType := &pb.CollectionType{Id: "ct-1", Mtime: 10, Name: "Seq", Icon: "folder"}
	assetType := &pb.AssetType{Id: "at-1", Mtime: 10, Name: "Model", Icon: "box"}
	col := &pb.Collection{Id: "c-1", CreatedAt: "2026-01-01", Mtime: 10, Name: "Shot01", CollectionTypeId: "ct-1", ParentId: ""}
	assetClean := &pb.Asset{Id: "a-clean", CreatedAt: "2026-01-01", Mtime: 10, Name: "Clean", Extension: ".blend", StatusId: "s-1", AssetTypeId: "at-1", CollectionId: "c-1"}
	assetDirty := &pb.Asset{Id: "a-dirty", CreatedAt: "2026-01-01", Mtime: 10, Name: "Dirty", Extension: ".blend", StatusId: "s-1", AssetTypeId: "at-1", CollectionId: "c-1"}

	// Snapshot fallback persists applied_cursor atomically.
	tx := db.MustBegin()
	res, err := ApplyChanges(ctx, tx, "u-1", "proj-1", &pb.ReplicaChangesResponse{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		VisibilitySubject: "u-1",
		SyncToken:         "tok-1",
		Cursor:            "cur-1",
		Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_SNAPSHOT,
		CompleteScopes:    []string{"asset"},
		Data: &pb.ProjectData{
			Roles:           []*pb.Role{role},
			Users:           []*pb.User{user},
			Statuses:        []*pb.Status{status},
			Tags:            []*pb.Tag{tag},
			CollectionTypes: []*pb.CollectionType{colType},
			AssetTypes:      []*pb.AssetType{assetType},
			Collections:     []*pb.Collection{col},
			Assets:          []*pb.Asset{assetClean, assetDirty},
		},
		VisibleEntities: []*pb.ReplicaEntityKey{
			{Scope: "asset", Id: "a-clean"},
			{Scope: "asset", Id: "a-dirty"},
		},
		EffectiveRole: role,
	}, ExpectedMarker{Check: true, SyncToken: "tok-0", Generation: 0})
	if err != nil {
		t.Fatalf("snapshot fallback failed: %v", err)
	}
	tx.Commit()
	if !res.Applied {
		t.Fatalf("expected snapshot apply")
	}

	// UP_TO_DATE is a no-op and preserves cursor.
	tx = db.MustBegin()
	upRes, err := ApplyChanges(ctx, tx, "u-1", "proj-1", &pb.ReplicaChangesResponse{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		VisibilitySubject: "u-1",
		SyncToken:         "tok-1",
		Cursor:            "cur-1",
		Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_UP_TO_DATE,
	}, ExpectedMarker{Check: true, SyncToken: "tok-1", Generation: res.Generation})
	if err != nil {
		t.Fatalf("up-to-date failed: %v", err)
	}
	state, _, err := LoadReplicaState(tx, "u-1", "proj-1")
	tx.Commit()
	if err != nil || upRes.Applied || state.AppliedCursor != "cur-1" {
		t.Fatalf("unexpected up-to-date result: res=%+v cursor=%q err=%v", upRes, state.AppliedCursor, err)
	}

	// UP_TO_DATE with a rotated SyncToken persists the token while preserving applied_cursor.
	tx = db.MustBegin()
	rotRes, err := ApplyChanges(ctx, tx, "u-1", "proj-1", &pb.ReplicaChangesResponse{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		VisibilitySubject: "u-1",
		SyncToken:         "tok-rotated",
		Cursor:            "cur-1",
		Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_UP_TO_DATE,
	}, ExpectedMarker{Check: true, SyncToken: "tok-1", Generation: res.Generation})
	if err != nil {
		t.Fatalf("up-to-date token rotation failed: %v", err)
	}
	state, _, err = LoadReplicaState(tx, "u-1", "proj-1")
	tx.Commit()
	var dbTok string
	db.Get(&dbTok, "SELECT value FROM config WHERE name = 'sync_token'")
	if err != nil || dbTok != "tok-rotated" || state.AppliedSyncToken != "tok-rotated" || state.AppliedCursor != "cur-1" || rotRes.Generation != res.Generation+1 {
		t.Fatalf("unexpected rotated up-to-date state: tok=%q state=%+v res=%+v err=%v", dbTok, state, rotRes, err)
	}
	db.MustExec(`UPDATE config SET value = 'tok-1' WHERE name = 'sync_token'`)
	db.MustExec(`UPDATE replica_state SET applied_sync_token = 'tok-1', replica_generation = ? WHERE account_id = 'u-1' AND project_id = 'proj-1'`, res.Generation)

	// Incremental apply inserts new row, deletes tag, and preserves EffectiveRoleJSON when omitted.
	tx = db.MustBegin()
	incRes, err := ApplyChanges(ctx, tx, "u-1", "proj-1", &pb.ReplicaChangesResponse{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		VisibilitySubject: "u-1",
		SyncToken:         "tok-2",
		Cursor:            "cur-2",
		Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_INCREMENTAL,
		Data: &pb.ProjectData{
			Assets: []*pb.Asset{
				{Id: "a-new", CreatedAt: "2026-01-01", Mtime: 20, Name: "NewAsset", Extension: ".blend", StatusId: "s-1", AssetTypeId: "at-1", CollectionId: "c-1"},
			},
		},
		Deletions: []*pb.Tomb{{TableName: "tag", Id: "t-1", Mtime: 20}},
	}, ExpectedMarker{Check: true, SyncToken: "tok-1", Generation: res.Generation})
	if err != nil {
		t.Fatalf("incremental apply failed: %v", err)
	}
	state, _, err = LoadReplicaState(tx, "u-1", "proj-1")
	tx.Commit()
	if err != nil || !incRes.Applied || state.AppliedCursor != "cur-2" || state.EffectiveRoleJSON == "" {
		t.Fatalf("unexpected incremental result: res=%+v cursor=%q roleJSON=%q err=%v", incRes, state.AppliedCursor, state.EffectiveRoleJSON, err)
	}

	var count int
	db.Get(&count, "SELECT COUNT(*) FROM asset WHERE id = 'a-new'")
	if count != 1 {
		t.Fatalf("expected a-new inserted")
	}
	db.Get(&count, "SELECT COUNT(*) FROM tag WHERE id = 't-1'")
	if count != 0 {
		t.Fatalf("expected t-1 deleted")
	}

	// BumpReplicaGeneration resets applied_cursor and rejects stale markers even when starting at generation 0.
	tx = db.MustBegin()
	if err := BumpReplicaGeneration(tx, "u-1", "proj-1"); err != nil {
		t.Fatal(err)
	}
	state, _, _ = LoadReplicaState(tx, "u-1", "proj-1")
	tx.Commit()
	if state.AppliedCursor != "" {
		t.Fatalf("expected empty cursor after generation bump, got %q", state.AppliedCursor)
	}

	tx = db.MustBegin()
	_, err = ApplyChanges(ctx, tx, "u-1", "proj-1", &pb.ReplicaChangesResponse{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		VisibilitySubject: "u-1",
		SyncToken:         "tok-3",
		Cursor:            "cur-3",
		Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_INCREMENTAL,
	}, ExpectedMarker{Check: true, SyncToken: "tok-2", Generation: 0})
	tx.Rollback()
	if !errors.Is(err, ErrStaleReplica) {
		t.Fatalf("expected ErrStaleReplica for generation 0 mismatch, got %v", err)
	}
}

func TestApplySnapshotInitializesBaselineIgnoringTimestamps(t *testing.T) {
	db := openMergeTestDB(t)
	ctx := context.Background()

	// Seed clean local rows with drifted download timestamps and no replica_baseline.
	db.MustExec(`INSERT INTO role (id, mtime, name, synced) VALUES ('r-1', 100, 'admin', 1)`)
	db.MustExec(`INSERT INTO user (id, mtime, added_at, first_name, last_name, username, email, role_id, synced) VALUES ('u-1', 100, '2026-01-01', 'A', 'B', 'ab', 'a@b.com', 'r-1', 1)`)
	db.MustExec(`INSERT INTO asset_type (id, mtime, name, icon, synced) VALUES ('at-1', 9999, 'Model', 'box', 1)`)
	db.MustExec(`INSERT INTO collection_type (id, mtime, name, icon, synced) VALUES ('ct-1', 9999, 'Seq', 'folder', 1)`)
	db.MustExec(`INSERT INTO status (id, mtime, name, short_name, color, synced) VALUES ('s-1', 9999, 'WIP', 'WIP', '#111111', 1)`)
	db.MustExec(`INSERT INTO dependency_type (id, mtime, name, synced) VALUES ('dt-1', 9999, 'linked', 1)`)
	db.MustExec(`INSERT INTO collection (id, created_at, mtime, name, collection_path, description, collection_type_id, parent_id, trashed, preview_id, is_shared, synced) VALUES ('c-1', '2026-12-25T03:21:51+01:00', 9999, 'Episodes', '/Episodes/', '', 'ct-1', '', 0, '', 0, 1)`)
	db.MustExec(`INSERT INTO asset (id, created_at, mtime, name, description, extension, is_resource, is_link, pointer, status_id, asset_type_id, collection_id, assignee_id, assigner_id, preview_id, trashed, synced) VALUES ('a-ts', '2026-12-25T03:21:51+01:00', 9999, 'Props', '', '.blend', 0, 0, '', 's-1', 'at-1', 'c-1', '', '', '', 0, 1)`)
	db.MustExec(`INSERT INTO asset (id, created_at, mtime, name, description, extension, is_resource, is_link, pointer, status_id, asset_type_id, collection_id, assignee_id, assigner_id, preview_id, trashed, synced) VALUES ('a-diff', '2026-12-23T18:08:33+01:00', 10, 'Room', '', '.blend', 0, 0, '', 's-1', 'at-1', 'c-1', 'u-1', '', '', 0, 1)`)

	// Pre-seed a stale timestamp-only conflict to verify self-healing.
	db.MustExec(`INSERT INTO replica_conflict (account_id, scope, entity_id, base_blob, remote_blob, remote_deleted, recorded_at) VALUES ('u-1', 'asset_type', 'at-1', NULL, X'01', 0, 50)`)

	snap := &pb.ReplicaChangesResponse{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		VisibilitySubject: "u-1",
		SyncToken:         "tok-1",
		Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_SNAPSHOT,
		Data: &pb.ProjectData{
			Roles:           []*pb.Role{{Id: "r-1", Mtime: 10, Name: "admin"}},
			Users:           []*pb.User{{Id: "u-1", Mtime: 10, AddedAt: "2026-01-01", FirstName: "A", LastName: "B", Username: "ab", Email: "a@b.com", RoleId: "r-1"}},
			AssetTypes:      []*pb.AssetType{{Id: "at-1", Mtime: 10, Name: "Model", Icon: "box"}},
			CollectionTypes: []*pb.CollectionType{{Id: "ct-1", Mtime: 10, Name: "Seq", Icon: "folder"}},
			Statuses:        []*pb.Status{{Id: "s-1", Mtime: 10, Name: "WIP", ShortName: "WIP", Color: "#111111"}},
			DependencyTypes: []*pb.DependencyType{{Id: "dt-1", Mtime: 10, Name: "linked"}},
			Collections:     []*pb.Collection{{Id: "c-1", CreatedAt: "2026-12-23T18:18:58+01:00", Mtime: 10, Name: "Episodes", CollectionTypeId: "ct-1", ParentId: ""}},
			Assets: []*pb.Asset{
				{Id: "a-ts", CreatedAt: "2026-12-23T18:08:33+01:00", Mtime: 10, Name: "Props", Extension: ".blend", StatusId: "s-1", AssetTypeId: "at-1", CollectionId: "c-1"},
				{Id: "a-diff", CreatedAt: "2026-12-23T18:08:33+01:00", Mtime: 10, Name: "Room", Extension: ".blend", StatusId: "s-1", AssetTypeId: "at-1", CollectionId: "c-1", AssigneeId: "u-1", AssignerId: "u-1"},
			},
		},
	}

	tx := db.MustBegin()
	res, err := ApplyChanges(ctx, tx, "u-1", "proj-1", snap, ExpectedMarker{Check: true, SyncToken: "tok-0", Generation: 0})
	if err != nil {
		t.Fatalf("apply snapshot failed: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// Only a-diff (real assigner_id mismatch) should conflict.
	if res.Conflicts != 1 {
		t.Fatalf("expected 1 conflict (a-diff only), got %+v", res)
	}
	var conflictKeys []string
	if err := db.Select(&conflictKeys, `SELECT scope || ':' || entity_id FROM replica_conflict WHERE account_id = 'u-1' ORDER BY scope, entity_id`); err != nil {
		t.Fatal(err)
	}
	if len(conflictKeys) != 1 || conflictKeys[0] != "asset:a-diff" {
		t.Fatalf("unexpected conflicts: %v", conflictKeys)
	}

	// Baselines must be seeded for all semantically matching rows (including stale-conflict at-1 and child a-ts).
	for _, key := range []struct{ scope, id string }{
		{"asset_type", "at-1"},
		{"collection_type", "ct-1"},
		{"status", "s-1"},
		{"dependency_type", "dt-1"},
		{"collection", "c-1"},
		{"asset", "a-ts"},
	} {
		var cnt int
		if err := db.Get(&cnt, `SELECT COUNT(*) FROM replica_baseline WHERE account_id = 'u-1' AND scope = ? AND entity_id = ?`, key.scope, key.id); err != nil {
			t.Fatal(err)
		}
		if cnt != 1 {
			t.Fatalf("expected baseline for %s/%s", key.scope, key.id)
		}
	}

	// Local timestamps must be normalized to canonical server values.
	var colMtime int64
	var colCreatedAt string
	if err := db.QueryRow(`SELECT mtime, created_at FROM collection WHERE id = 'c-1'`).Scan(&colMtime, &colCreatedAt); err != nil {
		t.Fatal(err)
	}
	if colMtime != 10 || colCreatedAt != "2026-12-23T18:18:58+01:00" {
		t.Fatalf("expected canonical collection timestamps, got mtime=%d created_at=%q", colMtime, colCreatedAt)
	}
	var assetMtime int64
	var assetCreatedAt string
	if err := db.QueryRow(`SELECT mtime, created_at FROM asset WHERE id = 'a-ts'`).Scan(&assetMtime, &assetCreatedAt); err != nil {
		t.Fatal(err)
	}
	if assetMtime != 10 || assetCreatedAt != "2026-12-23T18:08:33+01:00" {
		t.Fatalf("expected canonical asset timestamps, got mtime=%d created_at=%q", assetMtime, assetCreatedAt)
	}
	var atMtime int64
	if err := db.Get(&atMtime, `SELECT mtime FROM asset_type WHERE id = 'at-1'`); err != nil {
		t.Fatal(err)
	}
	if atMtime != 10 {
		t.Fatalf("expected canonical asset_type mtime 10, got %d", atMtime)
	}
}

func TestDiscardAndSyncSnapshotClearsProtectedLocalState(t *testing.T) {
	projectPath := filepath.Join(t.TempDir(), "project.clst")
	db, err := sqlx.Open("sqlite3", projectPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(repository.ProjectSchema); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('project_id', 'proj-1', 1, 1)`)
	db.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('sync_token', 'tok-old', 1, 1)`)
	db.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('dcc_prelaunch_hooks', '{"local":true}', 2, 0)`)
	db.MustExec(`INSERT INTO tag (id, mtime, name, synced) VALUES ('t-dirty', 2, 'local-only', 0)`)
	db.MustExec(`INSERT INTO tomb (id, mtime, table_name, synced) VALUES ('t-deleted', 2, 'tag', 0)`)
	db.MustExec(`INSERT INTO replica_state (account_id, project_id, applied_sync_token, applied_cursor, replica_generation, has_deferred_updates, access_revoked, updated_at)
		VALUES ('u-1', 'proj-1', 'tok-old', 'cur-old', 3, 1, 1, 1)`)
	db.MustExec(`INSERT INTO replica_conflict (account_id, scope, entity_id, recorded_at) VALUES ('u-1', 'tag', 't-dirty', 1)`)
	db.MustExec(`INSERT INTO replica_pending_publish (account_id, operation_id, project_id, expected_sync_token, intent_blob, created_at)
		VALUES ('u-1', 'op-1', 'proj-1', 'tok-old', X'01', 1)`)
	db.Close()

	role := &pb.Role{Id: "r-admin", Mtime: 10, Name: "admin", ViewAsset: true, ViewCollection: true}
	user := &pb.User{Id: "u-1", Mtime: 10, AddedAt: "2026-01-01", FirstName: "A", LastName: "B", Username: "ab", Email: "a@b.com", RoleId: "r-admin"}
	remoteTag := &pb.Tag{Id: "t-remote", Mtime: 10, Name: "remote-tag"}
	snap := &pb.ReplicaChangesResponse{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		VisibilitySubject: "u-1",
		SyncToken:         "tok-new",
		Cursor:            "cur-new",
		Mode:              pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_SNAPSHOT,
		CompleteScopes:    []string{"role", "user", "tag"},
		Data: &pb.ProjectData{
			Roles: []*pb.Role{role},
			Users: []*pb.User{user},
			Tags:  []*pb.Tag{remoteTag},
		},
		VisibleEntities: []*pb.ReplicaEntityKey{
			{Scope: "role", Id: "r-admin"},
			{Scope: "user", Id: "u-1"},
			{Scope: "tag", Id: "t-remote"},
		},
		EffectiveRole: role,
	}
	wire, err := proto.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") != "" {
			t.Errorf("expected empty cursor for discard snapshot, got %q", r.URL.Query().Get("cursor"))
		}
		w.Header().Set("Content-Type", "application/x-protobuf")
		_, _ = w.Write(wire)
	}))
	defer srv.Close()

	res, err := DiscardAndSyncSnapshot(context.Background(), projectPath, srv.URL, "u-1", "bearer")
	if err != nil {
		t.Fatalf("DiscardAndSyncSnapshot failed: %v", err)
	}
	if res.SyncToken != "tok-new" || res.Deferred {
		t.Fatalf("unexpected discard result: %+v", res)
	}

	verifyDB, err := utils.OpenDbReadOnly(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	defer verifyDB.Close()

	var cnt int
	verifyDB.Get(&cnt, "SELECT COUNT(*) FROM replica_conflict")
	if cnt != 0 {
		t.Fatalf("expected replica_conflict cleared, got %d", cnt)
	}
	verifyDB.Get(&cnt, "SELECT COUNT(*) FROM replica_pending_publish")
	if cnt != 0 {
		t.Fatalf("expected replica_pending_publish cleared, got %d", cnt)
	}
	verifyDB.Get(&cnt, "SELECT COUNT(*) FROM tag WHERE id = 't-dirty'")
	if cnt != 0 {
		t.Fatalf("expected dirty tag removed, got %d", cnt)
	}
	verifyDB.Get(&cnt, "SELECT COUNT(*) FROM tag WHERE id = 't-remote' AND synced = 1")
	if cnt != 1 {
		t.Fatalf("expected remote tag applied, got %d", cnt)
	}
	verifyDB.Get(&cnt, "SELECT COUNT(*) FROM tomb")
	if cnt != 0 {
		t.Fatalf("expected tombs cleared, got %d", cnt)
	}
	var cursor string
	verifyDB.Get(&cursor, "SELECT applied_cursor FROM replica_state WHERE account_id = 'u-1' AND project_id = 'proj-1'")
	if cursor != "cur-new" {
		t.Fatalf("expected cursor cur-new, got %q", cursor)
	}
	var deferred, revoked bool
	verifyDB.QueryRow("SELECT has_deferred_updates, access_revoked FROM replica_state WHERE account_id = 'u-1' AND project_id = 'proj-1'").Scan(&deferred, &revoked)
	if deferred || revoked {
		t.Fatalf("expected deferred=false revoked=false, got %v %v", deferred, revoked)
	}
}
