package update

import (
	"context"
	"testing"

	pb "clustta/internal/repository/repositorypb"

	"google.golang.org/protobuf/proto"
)

func TestReplicaConflictsListAndResolve(t *testing.T) {
	db := openMergeTestDB(t)
	ctx := context.Background()

	db.MustExec(`INSERT INTO status (id, mtime, name, short_name, color, synced) VALUES ('s-wip', 1, 'WIP', 'WIP', '#111111', 1), ('s-done', 1, 'Done', 'DN', '#00ff00', 1)`)
	db.MustExec(`INSERT INTO asset_type (id, mtime, name, icon, synced) VALUES ('at-1', 1, 'Model', 'box', 1)`)
	db.MustExec(`INSERT INTO collection_type (id, mtime, name, icon, synced) VALUES ('ct-1', 1, 'Shot', 'folder', 1)`)
	db.MustExec(`INSERT INTO collection (id, created_at, mtime, name, collection_type_id, parent_id, synced) VALUES ('c-1', '2026-01-01', 1, 'Shot01', 'ct-1', '', 1)`)
	db.MustExec(`INSERT INTO asset (id, created_at, mtime, name, extension, status_id, asset_type_id, collection_id, synced) VALUES ('a-1', '2026-01-01', 10, 'HeroLocal', '.blend', 's-wip', 'at-1', 'c-1', 0)`)
	db.MustExec(`INSERT INTO tag (id, mtime, name, synced) VALUES ('t-del', 10, 'OldTag', 0)`)
	db.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('project_icon', 'local-icon', 10, 0)`)
	db.MustExec(`INSERT INTO replica_state (account_id, project_id, applied_sync_token, replica_generation, has_deferred_updates, updated_at) VALUES ('u-1', 'proj-1', 'tok-1', 1, 1, 10)`)

	remoteAsset := &pb.Asset{
		Id:           "a-1",
		CreatedAt:    "2026-01-01",
		Mtime:        12,
		Name:         "HeroRemote",
		Extension:    ".blend",
		StatusId:     "s-done",
		AssetTypeId:  "at-1",
		CollectionId: "c-1",
	}
	remoteBlob, err := proto.MarshalOptions{Deterministic: true}.Marshal(remoteAsset)
	if err != nil {
		t.Fatal(err)
	}

	tx := db.MustBegin()
	if err := recordConflict(tx, "u-1", "asset", "a-1", nil, remoteBlob, false); err != nil {
		t.Fatal(err)
	}
	if err := recordConflict(tx, "u-1", "tag", "t-del", nil, nil, true); err != nil {
		t.Fatal(err)
	}
	if err := recordConflict(tx, "u-1", "config", "project_icon", nil, []byte("remote-icon"), false); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	tx = db.MustBegin()
	items, err := ListConflicts(ctx, tx, "u-1")
	tx.Rollback()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 conflicts, got %d: %+v", len(items), items)
	}
	byScope := make(map[string]ReplicaConflictItem, len(items))
	for _, it := range items {
		byScope[it.Scope] = it
	}
	assetItem := byScope["asset"]
	if assetItem.Local == nil || assetItem.Local.Name != "HeroLocal" || assetItem.Local.StatusName != "WIP" || assetItem.Local.StatusShortName != "WIP" || assetItem.Local.StatusColor != "#111111" || assetItem.Local.TypeIcon != "box" {
		t.Fatalf("unexpected local asset summary: %+v", assetItem.Local)
	}
	if assetItem.Remote == nil || assetItem.Remote.Name != "HeroRemote" || assetItem.Remote.StatusName != "Done" || assetItem.Remote.StatusShortName != "DN" || assetItem.Remote.StatusColor != "#00ff00" {
		t.Fatalf("unexpected remote asset summary: %+v", assetItem.Remote)
	}
	tagItem := byScope["tag"]
	if tagItem.Remote == nil || !tagItem.Remote.Deleted {
		t.Fatalf("expected remote tag summary marked deleted: %+v", tagItem.Remote)
	}
	cfgItem := byScope["config"]
	if cfgItem.Local == nil || cfgItem.Local.Value != "local-icon" || cfgItem.Remote == nil || cfgItem.Remote.Value != "remote-icon" {
		t.Fatalf("unexpected config summaries: local=%+v remote=%+v", cfgItem.Local, cfgItem.Remote)
	}

	// Keep local on asset a-1 preserves local name and updates baseline to remote.
	tx = db.MustBegin()
	if err := ResolveConflict(ctx, tx, "u-1", "proj-1", "asset", "a-1", ResolutionKeepLocal); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var assetName string
	db.Get(&assetName, "SELECT name FROM asset WHERE id = 'a-1'")
	if assetName != "HeroLocal" {
		t.Fatalf("expected HeroLocal preserved, got %q", assetName)
	}

	// Resolve remaining conflicts with use_remote.
	tx = db.MustBegin()
	resolved, err := ResolveAllConflicts(ctx, tx, "u-1", "proj-1", ResolutionUseRemote)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if resolved != 2 {
		t.Fatalf("expected 2 resolved, got %d", resolved)
	}
	var tagCount int
	db.Get(&tagCount, "SELECT COUNT(*) FROM tag WHERE id = 't-del'")
	if tagCount != 0 {
		t.Fatalf("expected remote-deleted tag removed")
	}
	var iconVal string
	db.Get(&iconVal, "SELECT value FROM config WHERE name = 'project_icon'")
	if iconVal != "remote-icon" {
		t.Fatalf("expected project_icon updated to remote-icon, got %q", iconVal)
	}
	var deferred bool
	db.Get(&deferred, "SELECT has_deferred_updates FROM replica_state WHERE account_id = 'u-1' AND project_id = 'proj-1'")
	if deferred {
		t.Fatalf("expected has_deferred_updates cleared after resolving all conflicts")
	}
}
