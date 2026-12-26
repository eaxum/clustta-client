package update

import (
	"context"
	"errors"
	"testing"

	"clustta/internal/repository"
	pb "clustta/internal/repository/repositorypb"
	"clustta/internal/repository/sync_service"

	"github.com/jmoiron/sqlx"
	"google.golang.org/protobuf/proto"
)

func seedBaselineRow(t *testing.T, tx *sqlx.Tx, accountID, scope, id string, msg proto.Message, mtime int64) {
	t.Helper()
	blob, err := proto.MarshalOptions{Deterministic: true}.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveBaseline(tx, accountID, scope, id, blob, mtime); err != nil {
		t.Fatal(err)
	}
}

func TestDiscardItemFromBaselineRequiresAppliedSyncToken(t *testing.T) {
	db := openMergeTestDB(t)
	tx := db.MustBegin()
	defer tx.Rollback()

	err := DiscardItemFromBaseline(context.Background(), tx, "u-1", "proj-1", "role", "r-1")
	if !errors.Is(err, ErrNoBaseline) {
		t.Fatalf("expected ErrNoBaseline, got %v", err)
	}
}

func TestDiscardItemFromBaselineRestoresEntitiesAndConfigsOffline(t *testing.T) {
	db := openMergeTestDB(t)
	ctx := context.Background()
	tx := db.MustBegin()
	defer tx.Rollback()

	tx.MustExec(`INSERT INTO replica_state (account_id, project_id, applied_sync_token, replica_generation, updated_at)
		VALUES ('u-1', 'proj-1', 'tok-1', 1, 1)`)

	role := &pb.Role{Id: "r-1", Mtime: 1, Name: "Artist", ViewAsset: true}
	user := &pb.User{Id: "u-1", Mtime: 1, AddedAt: "2026-01-01", FirstName: "Ada", LastName: "L", Username: "ada", Email: "ada@example.com", RoleId: "r-1"}
	tmpl := &pb.Template{Id: "tpl-1", Mtime: 1, Name: "OldTpl", Extension: ".blend", XxhashChecksum: "abc", FileSize: 10, Chunks: "c1"}
	dt := &pb.DependencyType{Id: "dt-1", Mtime: 1, Name: "linked"}

	seedBaselineRow(t, tx, "u-1", "role", "r-1", role, 1)
	seedBaselineRow(t, tx, "u-1", "user", "u-1", user, 1)
	seedBaselineRow(t, tx, "u-1", "template", "tpl-1", tmpl, 1)
	seedBaselineRow(t, tx, "u-1", "dependency_type", "dt-1", dt, 1)
	if err := saveBaseline(tx, "u-1", "config", "dcc_prelaunch_hooks", []byte(`{"v":1}`), 1); err != nil {
		t.Fatal(err)
	}

	// Simulate local unsynced mutations.
	tx.MustExec(`INSERT INTO role (id, mtime, name, view_asset, synced) VALUES ('r-1', 2, 'ArtistRenamed', 0, 0)`)
	tx.MustExec(`INSERT INTO role (id, mtime, name, view_asset, synced) VALUES ('r-other', 2, 'Other', 1, 1)`)
	tx.MustExec(`INSERT INTO user (id, mtime, added_at, first_name, last_name, username, email, role_id, synced)
		VALUES ('u-1', 2, '2026-01-01', 'Ada', 'L', 'ada', 'ada@example.com', 'r-other', 0)`)
	tx.MustExec(`INSERT INTO template (id, mtime, name, extension, xxhash_checksum, file_size, chunks, synced)
		VALUES ('tpl-1', 2, 'NewTpl', '.blend', 'abc', 10, 'c1', 0)`)
	tx.MustExec(`INSERT INTO dependency_type (id, mtime, name, synced) VALUES ('dt-1', 2, 'renamed', 0)`)
	tx.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('dcc_prelaunch_hooks', '{"v":2}', 2, 0)`)
	tx.MustExec(`INSERT INTO replica_conflict (account_id, scope, entity_id, recorded_at) VALUES ('u-1', 'role', 'r-1', 2)`)

	for _, tc := range []struct{ scope, id string }{
		{"role", "r-1"},
		{"user", "u-1"},
		{"template", "tpl-1"},
		{"dependency_type", "dt-1"},
		{"config", "dcc_prelaunch_hooks"},
	} {
		if err := DiscardItemFromBaseline(ctx, tx, "u-1", "proj-1", tc.scope, tc.id); err != nil {
			t.Fatalf("discard %s/%s failed: %v", tc.scope, tc.id, err)
		}
	}

	var roleName, userRoleID, tplName, dtName, hooksVal string
	var conflictCount int
	tx.Get(&roleName, "SELECT name FROM role WHERE id = 'r-1' AND synced = 1")
	tx.Get(&userRoleID, "SELECT role_id FROM user WHERE id = 'u-1' AND synced = 1")
	tx.Get(&tplName, "SELECT name FROM template WHERE id = 'tpl-1' AND synced = 1")
	tx.Get(&dtName, "SELECT name FROM dependency_type WHERE id = 'dt-1' AND synced = 1")
	tx.Get(&hooksVal, "SELECT value FROM config WHERE name = 'dcc_prelaunch_hooks' AND synced = 1")
	tx.Get(&conflictCount, "SELECT COUNT(*) FROM replica_conflict")

	if roleName != "Artist" || userRoleID != "r-1" || tplName != "OldTpl" || dtName != "linked" || hooksVal != `{"v":1}` {
		t.Fatalf("unexpected restored state: role=%q userRole=%q tpl=%q dt=%q hooks=%q", roleName, userRoleID, tplName, dtName, hooksVal)
	}
	if conflictCount != 0 {
		t.Fatalf("expected conflict cleared, got %d", conflictCount)
	}
}

func TestDiscardItemFromBaselineLocalNewAndDeletedAndDependents(t *testing.T) {
	db := openMergeTestDB(t)
	ctx := context.Background()
	tx := db.MustBegin()
	defer tx.Rollback()

	tx.MustExec(`INSERT INTO replica_state (account_id, project_id, applied_sync_token, replica_generation, updated_at)
		VALUES ('u-1', 'proj-1', 'tok-1', 1, 1)`)

	// Locally-created role with an unsynced user must return ErrUnsyncedDependents.
	tx.MustExec(`INSERT INTO role (id, mtime, name, synced) VALUES ('r-local', 2, 'Local', 0)`)
	tx.MustExec(`INSERT INTO user (id, mtime, added_at, first_name, last_name, username, email, role_id, synced)
		VALUES ('u-local', 2, '2026-01-01', 'B', 'C', 'bc', 'bc@example.com', 'r-local', 0)`)
	if err := DiscardItemFromBaseline(ctx, tx, "u-1", "proj-1", "role", "r-local"); !errors.Is(err, ErrUnsyncedDependents) {
		t.Fatalf("expected ErrUnsyncedDependents, got %v", err)
	}
	// After discarding the unsynced user, the local role discards cleanly.
	if err := DiscardItemFromBaseline(ctx, tx, "u-1", "proj-1", "user", "u-local"); err != nil {
		t.Fatal(err)
	}
	if err := DiscardItemFromBaseline(ctx, tx, "u-1", "proj-1", "role", "r-local"); err != nil {
		t.Fatal(err)
	}
	var count int
	tx.Get(&count, "SELECT COUNT(*) FROM role WHERE id = 'r-local'")
	if count != 0 {
		t.Fatalf("expected local role deleted, got %d", count)
	}

	// Deleted synced role restores from baseline and clears its tomb.
	role := &pb.Role{Id: "r-del", Mtime: 1, Name: "DeletedRole"}
	seedBaselineRow(t, tx, "u-1", "role", "r-del", role, 1)
	tx.MustExec(`INSERT INTO tomb (id, mtime, table_name, synced) VALUES ('r-del', 2, 'role', 0)`)
	if err := DiscardItemFromBaseline(ctx, tx, "u-1", "proj-1", "role", "r-del"); err != nil {
		t.Fatal(err)
	}
	tx.Get(&count, "SELECT COUNT(*) FROM role WHERE id = 'r-del' AND synced = 1")
	if count != 1 {
		t.Fatalf("expected deleted role restored, got %d", count)
	}
	tx.Get(&count, "SELECT COUNT(*) FROM tomb WHERE id = 'r-del' AND table_name = 'role'")
	if count != 0 {
		t.Fatalf("expected role tomb cleared, got %d", count)
	}
}

func TestDiscardAssetFromBaselineRestoresChildren(t *testing.T) {
	db := openMergeTestDB(t)
	ctx := context.Background()
	tx := db.MustBegin()
	defer tx.Rollback()

	tx.MustExec(`INSERT INTO replica_state (account_id, project_id, applied_sync_token, replica_generation, updated_at)
		VALUES ('u-1', 'proj-1', 'tok-1', 1, 1)`)
	tx.MustExec(`INSERT INTO status (id, mtime, name, short_name, color, synced) VALUES ('s-1', 1, 'WIP', 'WIP', '#111111', 1)`)
	tx.MustExec(`INSERT INTO asset_type (id, mtime, name, icon, synced) VALUES ('at-1', 1, 'Model', 'box', 1)`)
	tx.MustExec(`INSERT INTO tag (id, mtime, name, synced) VALUES ('tag-1', 1, 'hero', 1)`)

	baseAsset := &pb.Asset{
		Id: "a-1", CreatedAt: "2026-01-01", Mtime: 1, Name: "Hero", Extension: ".blend",
		StatusId: "s-1", AssetTypeId: "at-1",
	}
	baseTag := &pb.AssetTag{Id: "atag-1", Mtime: 1, AssetId: "a-1", TagId: "tag-1"}
	seedBaselineRow(t, tx, "u-1", "asset", "a-1", baseAsset, 1)
	seedBaselineRow(t, tx, "u-1", "asset_tag", "atag-1", baseTag, 1)

	// Local edits: rename asset, delete baseline tag, add unsynced tag.
	tx.MustExec(`INSERT INTO asset (id, created_at, mtime, name, extension, status_id, asset_type_id, synced)
		VALUES ('a-1', '2026-01-01', 2, 'HeroEdited', '.blend', 's-1', 'at-1', 0)`)
	tx.MustExec(`INSERT INTO tag (id, mtime, name, synced) VALUES ('tag-2', 2, 'extra', 1)`)
	tx.MustExec(`INSERT INTO asset_tag (id, mtime, asset_id, tag_id, synced) VALUES ('atag-local', 2, 'a-1', 'tag-2', 0)`)
	tx.MustExec(`INSERT INTO tomb (id, mtime, table_name, synced) VALUES ('atag-1', 2, 'asset_tag', 0)`)

	if err := DiscardItemFromBaseline(ctx, tx, "u-1", "proj-1", "asset", "a-1"); err != nil {
		t.Fatal(err)
	}

	var name string
	tx.Get(&name, "SELECT name FROM asset WHERE id = 'a-1' AND synced = 1")
	if name != "Hero" {
		t.Fatalf("expected restored asset name Hero, got %q", name)
	}
	var baseTagCount, localTagCount, tombCount int
	tx.Get(&baseTagCount, "SELECT COUNT(*) FROM asset_tag WHERE id = 'atag-1' AND synced = 1")
	tx.Get(&localTagCount, "SELECT COUNT(*) FROM asset_tag WHERE id = 'atag-local'")
	tx.Get(&tombCount, "SELECT COUNT(*) FROM tomb WHERE id = 'atag-1'")
	if baseTagCount != 1 || localTagCount != 0 || tombCount != 0 {
		t.Fatalf("unexpected child state: baseTag=%d localTag=%d tomb=%d", baseTagCount, localTagCount, tombCount)
	}
}

func TestDiscardItemFromBaselineMissingConfigFallsBackSafely(t *testing.T) {
	db := openMergeTestDB(t)
	tx := db.MustBegin()
	defer tx.Rollback()

	tx.MustExec(`INSERT INTO replica_state (account_id, project_id, applied_sync_token, replica_generation, updated_at)
		VALUES ('u-1', 'proj-1', 'tok-1', 1, 1)`)
	tx.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('dcc_prelaunch_hooks', '{"hooks":[{"id":"h-1"}]}', 2, 0)`)

	err := DiscardItemFromBaseline(context.Background(), tx, "u-1", "proj-1", "config", "dcc_prelaunch_hooks")
	if !errors.Is(err, ErrNoBaseline) {
		t.Fatalf("expected ErrNoBaseline for missing config baseline, got %v", err)
	}
	var hooksVal string
	if err := tx.Get(&hooksVal, "SELECT value FROM config WHERE name = 'dcc_prelaunch_hooks'"); err != nil {
		t.Fatalf("expected local hook config to stay untouched, got err=%v", err)
	}
	if hooksVal != `{"hooks":[{"id":"h-1"}]}` {
		t.Fatalf("unexpected hooks value: %q", hooksVal)
	}
}

func TestBuildPublishRequestAndReconcileReceiptPersistConfigBaseline(t *testing.T) {
	db := openMergeTestDB(t)
	ctx := context.Background()
	tx := db.MustBegin()
	defer tx.Rollback()

	tx.MustExec(`INSERT INTO config (name, value, mtime, synced) VALUES ('dcc_prelaunch_hooks', '{"hooks":[{"id":"h-1"}]}', 5, 0)`)

	req := BuildPublishRequest(tx, "proj-1", "tok-0", sync_service.ProjectData{
		ProjectConfigs: []repository.ProjectConfig{{
			Name:  repository.PreLaunchHooksConfig,
			Value: `{"hooks":[{"id":"h-1"}]}`,
			Mtime: 5,
		}},
	})
	if len(req.Settings) != 1 || req.Settings[0].Key != repository.PreLaunchHooksConfig {
		t.Fatalf("expected dcc_prelaunch_hooks in req.Settings, got %+v", req.Settings)
	}
	if err := RecordPendingPublish(tx, "u-1", req); err != nil {
		t.Fatal(err)
	}

	mtime := int64(5)
	receipt := &pb.ReplicaPublishReceipt{
		ContractVersion:   ContractVersion,
		ProjectId:         "proj-1",
		OperationId:       req.OperationId,
		PreviousSyncToken: "tok-0",
		SyncToken:         "tok-1",
		AcceptedSettings: []*pb.ReplicaSetting{{
			Key:   repository.PreLaunchHooksConfig,
			Value: []byte(`{"hooks":[{"id":"h-1"}]}`),
			Mtime: &mtime,
		}},
	}
	if _, err := ReconcilePublishReceipt(ctx, tx, "u-1", req, receipt); err != nil {
		t.Fatal(err)
	}

	var synced bool
	if err := tx.Get(&synced, "SELECT synced FROM config WHERE name = 'dcc_prelaunch_hooks'"); err != nil || !synced {
		t.Fatalf("expected hooks config synced=true, got %v (err=%v)", synced, err)
	}
	var baseBlob []byte
	var baseMtime int64
	if err := tx.QueryRow(
		"SELECT canonical_blob, canonical_mtime FROM replica_baseline WHERE account_id = 'u-1' AND scope = 'config' AND entity_id = 'dcc_prelaunch_hooks'",
	).Scan(&baseBlob, &baseMtime); err != nil {
		t.Fatalf("expected config baseline saved, got err=%v", err)
	}
	if string(baseBlob) != `{"hooks":[{"id":"h-1"}]}` || baseMtime != 5 {
		t.Fatalf("unexpected config baseline: blob=%q mtime=%d", string(baseBlob), baseMtime)
	}
}
