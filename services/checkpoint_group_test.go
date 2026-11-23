package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"clustta/internal/utils"
)

func groupTestRequest(t *testing.T, project string, entries ...CheckpointGroupEntry) CheckpointGroupRequest {
	t.Helper()
	preview, err := PreviewCheckpointGroup(project, entries)
	if err != nil {
		t.Fatal(err)
	}
	return CheckpointGroupRequest{Message: "Selected changes", Entries: preview}
}

func TestCheckpointGroupAtomicAddModifyAndRetry(t *testing.T) {
	project, root := setupTrackAssetProject(t)
	first := createTrackAssetTestFile(t, root, "first.uasset")
	tracked, err := trackAsset(project, TrackAssetOptions{FilePath: first}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(first, []byte("updated"), 0o600); err != nil {
		t.Fatal(err)
	}
	createTrackAssetTestFile(t, root, "second.uasset")
	request := groupTestRequest(t, project, CheckpointGroupEntry{Path: "first.uasset"}, CheckpointGroupEntry{Path: "second.uasset"})
	result, err := CreateCheckpointGroup(context.Background(), project, "first-request", request, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Synced || len(result.Checkpoints) != 2 || result.Entries[0].AssetID != tracked.Asset.Id {
		t.Fatalf("unexpected result: %+v", result)
	}
	for _, checkpoint := range result.Checkpoints {
		if checkpoint.GroupId != result.GroupID {
			t.Fatal("group IDs differ")
		}
	}
	repeated, err := CreateCheckpointGroup(context.Background(), project, "first-request", request, nil)
	if err != nil || repeated.GroupID != result.GroupID {
		t.Fatalf("retry duplicated group: %+v %v", repeated, err)
	}
	request.Message = "different request"
	if _, err = CreateCheckpointGroup(context.Background(), project, "first-request", request, nil); err == nil {
		t.Fatal("accepted changed request with same key")
	}
}

func TestCheckpointGroupRollsBackWhenSourceChanges(t *testing.T) {
	project, root := setupTrackAssetProject(t)
	first := createTrackAssetTestFile(t, root, "first.uasset")
	createTrackAssetTestFile(t, root, "second.uasset")
	request := groupTestRequest(t, project, CheckpointGroupEntry{Path: "first.uasset"}, CheckpointGroupEntry{Path: "second.uasset"})
	_, err := CreateCheckpointGroup(context.Background(), project, "rollback", request, func(_ string, progress int) {
		if progress == 90 {
			if err := os.WriteFile(first, []byte("changed during ingestion"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	})
	if !errors.Is(err, ErrCheckpointGroupChanged) {
		t.Fatalf("expected source change, got %v", err)
	}
	db, err := utils.OpenDb(project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err = db.Get(&count, "SELECT COUNT(*) FROM asset"); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("partial assets committed: %d", count)
	}
}

func TestCheckpointGroupRejectsStaleReviewAndCancellation(t *testing.T) {
	project, root := setupTrackAssetProject(t)
	first := createTrackAssetTestFile(t, root, "first.uasset")
	request := groupTestRequest(t, project, CheckpointGroupEntry{Path: "first.uasset"})
	if err := os.WriteFile(first, []byte("changed after review"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateCheckpointGroup(context.Background(), project, "stale", request, nil); !errors.Is(err, ErrCheckpointGroupChanged) {
		t.Fatalf("expected stale review, got %v", err)
	}
	request = groupTestRequest(t, project, CheckpointGroupEntry{Path: "first.uasset"})
	ctx, cancel := context.WithCancel(context.Background())
	_, err := CreateCheckpointGroup(ctx, project, "cancel", request, func(_ string, progress int) {
		if progress >= 40 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestCheckpointGroupRenameDeleteAndPermissions(t *testing.T) {
	project, root := setupTrackAssetProject(t)
	file := createTrackAssetTestFile(t, root, "old.uasset")
	tracked, err := trackAsset(project, TrackAssetOptions{FilePath: file}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(file, filepath.Join(root, "new.uasset")); err != nil {
		t.Fatal(err)
	}
	entries := []CheckpointGroupEntry{{Path: "new.uasset", FromPath: "old.uasset", Action: "rename"}}
	if _, err = PreviewCheckpointGroup(project, entries); err == nil {
		t.Fatal("rename accepted without update permission")
	}
	db, err := utils.OpenDb(project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("UPDATE role SET update_asset = 1, delete_asset = 1"); err != nil {
		t.Fatal(err)
	}
	result, err := CreateCheckpointGroup(context.Background(), project, "rename", groupTestRequest(t, project, entries...), nil)
	if err != nil || result.Entries[0].AssetID != tracked.Asset.Id {
		t.Fatalf("rename lost identity: %+v %v", result, err)
	}
	if err = os.Remove(filepath.Join(root, "new.uasset")); err != nil {
		t.Fatal(err)
	}
	request := groupTestRequest(t, project, CheckpointGroupEntry{Path: "new.uasset", Action: "delete"})
	if _, err = CreateCheckpointGroup(context.Background(), project, "delete", request, nil); err != nil {
		t.Fatal(err)
	}
	var trashed bool
	if err = db.Get(&trashed, "SELECT trashed FROM asset WHERE id = ?", tracked.Asset.Id); err != nil || !trashed {
		t.Fatalf("asset not recoverably trashed: %v", err)
	}
}

func TestCheckpointGroupPathValidation(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"../escape.uasset", "C:/escape.uasset", "Content/../file.uasset", "Content\\file.uasset", "Saved/file.uasset", "Content//file.uasset"} {
		if _, err := groupPath(root, path); err == nil {
			t.Errorf("accepted %q", path)
		}
	}
}

func TestCheckpointGroupReviewRevalidatesPermissionsAndCase(t *testing.T) {
	project, root := setupTrackAssetProject(t)
	file := createTrackAssetTestFile(t, root, "Tracked.uasset")
	if _, err := trackAsset(project, TrackAssetOptions{FilePath: file}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := PreviewCheckpointGroup(project, []CheckpointGroupEntry{{Path: "tracked.uasset"}}); err == nil {
		t.Fatal("accepted case alias")
	}
	if err := os.WriteFile(file, []byte("new content"), 0o600); err != nil {
		t.Fatal(err)
	}
	request := groupTestRequest(t, project, CheckpointGroupEntry{Path: "Tracked.uasset"})
	db, err := utils.OpenDb(project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("UPDATE role SET create_checkpoint = 0"); err != nil {
		t.Fatal(err)
	}
	if _, err = CreateCheckpointGroup(context.Background(), project, "permission-change", request, nil); err == nil {
		t.Fatal("accepted revoked checkpoint permission")
	}
	var count int
	if err = db.Get(&count, "SELECT COUNT(*) FROM asset_checkpoint"); err != nil || count != 1 {
		t.Fatalf("unexpected checkpoint count %d: %v", count, err)
	}
}

func TestCheckpointGroupDeletePreviewDoesNotDelete(t *testing.T) {
	project, root := setupTrackAssetProject(t)
	file := createTrackAssetTestFile(t, root, "delete.uasset")
	if _, err := trackAsset(project, TrackAssetOptions{FilePath: file}, nil); err != nil {
		t.Fatal(err)
	}
	db, err := utils.OpenDb(project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("UPDATE role SET delete_asset = 1"); err != nil {
		t.Fatal(err)
	}
	request := groupTestRequest(t, project, CheckpointGroupEntry{Path: "delete.uasset", Action: "delete"})
	if _, err = os.Stat(file); err != nil {
		t.Fatal("delete preview removed the file")
	}
	if _, err = CreateCheckpointGroup(context.Background(), project, "existing-delete", request, nil); err == nil {
		t.Fatal("accepted deletion while working file still exists")
	}
}
