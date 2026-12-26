package sync_service

import (
	"clustta/internal/repository/models"
	"testing"
)

func TestAssetDownloadTrackerSingleAndSharedChunks(t *testing.T) {
	checkpoints := []models.Checkpoint{
		{Id: "cp-a", AssetId: "asset-a", FileSize: 200, Chunks: "shared,unique-a"},
		{Id: "cp-b", AssetId: "asset-b", FileSize: 100, Chunks: "shared"},
	}
	missing := map[string]bool{"shared": true, "unique-a": true}
	progress := map[string][]uint8{}
	ready := []string{}
	tracker := newAssetDownloadTracker(
		checkpoints,
		missing,
		func(assetID string, pct uint8) {
			progress[assetID] = append(progress[assetID], pct)
		},
		func(assetID string) {
			ready = append(ready, assetID)
		},
	)

	tracker.observeChunk("shared", 100)
	if got := progress["asset-a"]; len(got) != 1 || got[0] != 50 {
		t.Fatalf("asset-a after shared chunk = %v, want [50]", got)
	}
	if got := progress["asset-b"]; len(got) != 1 || got[0] != 100 {
		t.Fatalf("asset-b after shared chunk = %v, want [100]", got)
	}
	if len(ready) != 1 || ready[0] != "asset-b" {
		t.Fatalf("ready after shared chunk = %v, want [asset-b]", ready)
	}

	// Duplicate observation must not emit ready again.
	tracker.observeChunk("shared", 10)
	if len(ready) != 1 {
		t.Fatalf("duplicate missing chunk fired ready twice: %v", ready)
	}

	// Oversized chunk clamps cleanly to 100 and marks asset-a ready.
	tracker.observeChunk("unique-a", 150)
	if got := progress["asset-a"]; len(got) != 2 || got[1] != 100 {
		t.Fatalf("asset-a after unique-a chunk = %v, want [50 100]", got)
	}
	if len(ready) != 2 || ready[1] != "asset-a" {
		t.Fatalf("ready after unique-a chunk = %v, want [asset-b asset-a]", ready)
	}
}

func TestAssetDownloadTrackerDuplicateHashWithinCheckpoint(t *testing.T) {
	checkpoints := []models.Checkpoint{
		{Id: "cp-dup", AssetId: "asset-dup", FileSize: 300, Chunks: "dup,dup,tail"},
	}
	missing := map[string]bool{"dup": true, "tail": true}
	last := map[string]uint8{}
	readyCount := 0
	tracker := newAssetDownloadTracker(
		checkpoints,
		missing,
		func(assetID string, pct uint8) {
			last[assetID] = pct
		},
		func(string) {
			readyCount++
		},
	)

	tracker.observeChunk("dup", 100)
	if last["asset-dup"] != 66 {
		t.Fatalf("duplicate chunk progress = %d, want 66", last["asset-dup"])
	}
	if readyCount != 0 {
		t.Fatalf("asset became ready before tail chunk arrived: %d", readyCount)
	}
	tracker.observeChunk("tail", 100)
	if last["asset-dup"] != 100 || readyCount != 1 {
		t.Fatalf("final chunk progress = %d, readyCount = %d; want 100, 1", last["asset-dup"], readyCount)
	}
}

func TestAssetDownloadTrackerCachedAndZeroByteCheckpoints(t *testing.T) {
	checkpoints := []models.Checkpoint{
		{Id: "cp-cached", AssetId: "asset-cached", FileSize: 500, Chunks: "c1,c2"},
		{Id: "cp-zero", AssetId: "asset-zero", FileSize: 0, Chunks: "c3"},
		{Id: "cp-active", AssetId: "asset-active", FileSize: 100, Chunks: "c3"},
	}
	missing := map[string]bool{"c3": true}
	last := map[string]uint8{}
	ready := []string{}
	tracker := newAssetDownloadTracker(
		checkpoints,
		missing,
		func(assetID string, pct uint8) {
			last[assetID] = pct
		},
		func(assetID string) {
			ready = append(ready, assetID)
		},
	)

	if last["asset-cached"] != 100 {
		t.Fatalf("cached asset progress = %d, want 100", last["asset-cached"])
	}
	if len(ready) != 1 || ready[0] != "asset-cached" {
		t.Fatalf("initial ready = %v, want [asset-cached]", ready)
	}
	if last["asset-zero"] != 100 {
		t.Fatalf("zero-byte asset progress = %d, want 100", last["asset-zero"])
	}
	tracker.finishDownload()
	if last["asset-active"] != 100 || len(ready) != 3 {
		t.Fatalf("after finishDownload: active = %d, ready = %v", last["asset-active"], ready)
	}
}
