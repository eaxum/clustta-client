package services

import (
	"clustta/internal/activity"
	"clustta/internal/repository/models"
	"clustta/internal/transfer"
	"clustta/output"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDependencyBuildRequiresFingerprintBeforeQueue(t *testing.T) {
	before := len(activities.List().Operations)
	_, err := (&CheckpointService{}).ExecuteDependencyBuildPlan("missing", "", "asset", "", nil, false)
	if err == nil || !strings.Contains(err.Error(), "fingerprint is required") {
		t.Fatalf("expected fingerprint error, got %v", err)
	}
	if after := len(activities.List().Operations); after != before {
		t.Fatalf("invalid build created activity: %d before, %d after", before, after)
	}
}

func TestActivityRetainsDownloadDetailsDuringRestoration(t *testing.T) {
	id, ctx := activities.Start(context.Background(), activity.Operation{Title: "Fetching assets"})
	t.Cleanup(func() { activities.Finish(id, nil); activities.Dismiss(id) })
	action := &transferAction{id: id, ctx: ctx}
	action.assets([]models.Asset{{Id: "asset", Name: "Scene", Extension: ".blend", CollectionId: "collection"}})
	action.downloaded(800, 1000, "Receiving 800 B/1 KB", "Data saved: 400 B (50.00%)")
	action.report(output.ProgressReport{Message: "Restoring Scene.blend", Current: 1, Total: 2, Percentage: 50})
	for _, operation := range activities.List().Operations {
		if operation.ID != id {
			continue
		}
		if operation.Title != "Fetching Scene" {
			t.Fatalf("generic fetch title retained: %s", operation.Title)
		}
		if operation.DownloadMessage != "Receiving 800 B/1 KB" || operation.ExtraMessage != "Data saved: 400 B (50.00%)" {
			t.Fatalf("download details lost during restoration: %+v", operation)
		}
		if len(operation.Assets) != 1 || operation.Assets[0].Extension != ".blend" || operation.Assets[0].Name != "Scene" || operation.Assets[0].CollectionID != "collection" {
			t.Fatalf("asset display details missing: %+v", operation.Assets)
		}
		return
	}
	t.Fatal("activity missing")
}

func TestTransferRejectsFileCreatedDuringDownload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "asset.blend")
	state, err := captureTransferFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.verify(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("local changes"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := state.verify(path); err == nil {
		t.Fatal("would overwrite a file created during download")
	}
}

func TestActivityRebuildingProgressSpansAllAssets(t *testing.T) {
	id, ctx := activities.Start(context.Background(), activity.Operation{})
	t.Cleanup(func() { activities.Finish(id, nil); activities.Dismiss(id) })
	action := &transferAction{id: id, ctx: ctx}
	for _, step := range []struct {
		index, current, total int
		want                  float64
	}{
		{0, 50, 100, 25}, {0, 100, 100, 50}, {1, 0, 100, 50}, {1, 50, 100, 75}, {1, 100, 100, 99},
	} {
		action.rebuilding(step.index, 2, step.current, step.total, "Asset")
		for _, operation := range activities.List().Operations {
			if operation.ID == id && operation.Percentage != step.want {
				t.Fatalf("progress = %v, want %v", operation.Percentage, step.want)
			}
		}
	}
}

func TestCancelledContextStopsBridgeTransferBeforeQueue(t *testing.T) {
	before := len(activities.List().Operations)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := ExecuteDependencyBuildPlanContext(ctx, "missing", "", "asset", "fingerprint", nil, false, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("ExecuteDependencyBuildPlanContext expected context.Canceled, got %v", err)
	}
	if _, err := RevertContext(ctx, "missing", "", []string{"asset"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("RevertContext expected context.Canceled, got %v", err)
	}
	if err := RevertToCheckpointActivity(ctx, "missing", "", "asset", "checkpoint", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("RevertToCheckpointActivity expected context.Canceled, got %v", err)
	}
	if after := len(activities.List().Operations); after != before {
		t.Fatalf("cancelled transfers created activity entries: %d before, %d after", before, after)
	}
}

func TestActivityRebuildingAssetAndRestoredProgress(t *testing.T) {
	id, ctx := activities.Start(context.Background(), activity.Operation{})
	t.Cleanup(func() { activities.Finish(id, nil); activities.Dismiss(id) })
	action := &transferAction{id: id, ctx: ctx}
	action.assets([]models.Asset{{Id: "asset-1", Name: "Hero"}})
	action.setAssetFileSizes(map[string]int64{"asset-1": 2048})

	for _, step := range []struct {
		current, total int
		wantRebuild    uint8
		wantOp         float64
	}{
		{0, 100, 0, 0},
		{50, 100, 50, 25},
		{100, 100, 100, 50},
	} {
		action.rebuildingAsset("asset-1", 0, 2, step.current, step.total, "Hero")
		for _, operation := range activities.List().Operations {
			if operation.ID != id {
				continue
			}
			if operation.AssetProgress["asset-1"] != 100 {
				t.Fatalf("asset download progress = %d, want 100", operation.AssetProgress["asset-1"])
			}
			if operation.RebuildingAssetID != "asset-1" || operation.RebuildingPercentage != step.wantRebuild {
				t.Fatalf("rebuilding = (%q, %d), want (%q, %d)", operation.RebuildingAssetID, operation.RebuildingPercentage, "asset-1", step.wantRebuild)
			}
			if operation.Percentage != step.wantOp {
				t.Fatalf("operation percentage = %v, want %v", operation.Percentage, step.wantOp)
			}
			if operation.Assets[0].FileSize != 2048 {
				t.Fatalf("asset file size = %d, want 2048", operation.Assets[0].FileSize)
			}
		}
	}

	action.restored([]string{"asset-1"})
	for _, operation := range activities.List().Operations {
		if operation.ID != id {
			continue
		}
		if operation.AssetProgress["asset-1"] != 100 {
			t.Fatalf("restored asset progress = %d, want 100", operation.AssetProgress["asset-1"])
		}
		if operation.RebuildingAssetID != "" || operation.RebuildingPercentage != 0 {
			t.Fatalf("restored asset did not clear rebuilding state: (%q, %d)", operation.RebuildingAssetID, operation.RebuildingPercentage)
		}
	}
}

func TestRebuildPipelineRunsDuringDownloadAndPropagatesErrors(t *testing.T) {
	rebuiltWhileDownloading := make(chan string, 1)
	var opRebuildCalls int
	pipeline := newRebuildPipeline(
		context.Background(),
		2,
		func(index, count, current, total int, name string) {
			opRebuildCalls++
		},
		func(assetID string, current, total int) {},
		func(ctx context.Context, assetID string, index, total int, report rebuildProgressFunc) error {
			report(1, 2, assetID)
			if assetID == "a1" {
				rebuiltWhileDownloading <- assetID
			}
			report(2, 2, assetID)
			return nil
		},
	)

	pipeline.enqueue("a1")
	pipeline.enqueue("a1")
	if got := <-rebuiltWhileDownloading; got != "a1" {
		t.Fatalf("expected a1 to rebuild before download finished, got %q", got)
	}
	if opRebuildCalls != 0 {
		t.Fatalf("operation rebuild bar updated during active download: %d", opRebuildCalls)
	}
	if err := pipeline.finish([]string{"a1", "a2"}); err != nil {
		t.Fatalf("pipeline.finish failed: %v", err)
	}
	if opRebuildCalls != 2 {
		t.Fatalf("expected 2 operation rebuild reports after download finished, got %d", opRebuildCalls)
	}

	failing := newRebuildPipeline(
		context.Background(),
		1,
		nil,
		nil,
		func(ctx context.Context, assetID string, index, total int, report rebuildProgressFunc) error {
			return errors.New("boom")
		},
	)
	failing.enqueue("a1")
	if err := failing.finish(nil); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected boom error from failing pipeline, got %v", err)
	}
}

func TestRebuildPipelineDoesNotDeadlockWithChunkWrites(t *testing.T) {
	projectPath := filepath.Join(t.TempDir(), "project.clst")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pipeline := newRebuildPipeline(
		ctx,
		2,
		nil,
		nil,
		func(rebuildCtx context.Context, assetID string, index, total int, report rebuildProgressFunc) error {
			release, err := transfer.Write(rebuildCtx, projectPath)
			if err != nil {
				return err
			}
			defer release()
			return nil
		},
	)

	pipeline.enqueue("cached")
	// Simulate storeReceivedChunks acquiring transfer.Write while the download is active.
	for i := 0; i < 3; i++ {
		release, err := transfer.Write(ctx, projectPath)
		if err != nil {
			pipeline.abort()
			t.Fatalf("simulated chunk write blocked on transfer.Write: %v", err)
		}
		release()
	}
	pipeline.enqueue("downloaded")
	if err := pipeline.finish([]string{"cached", "downloaded"}); err != nil {
		t.Fatalf("pipeline.finish failed: %v", err)
	}
}
