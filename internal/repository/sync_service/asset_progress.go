package sync_service

import (
	"clustta/internal/repository/models"
	"context"
	"strings"
	"sync"
)

const (
	maxDownloadPercentage = 100
	unsetProgressSentinel = 255
)

type assetProgressKey struct{}
type assetReadyKey struct{}

// AssetProgressCallback reports per-asset download progress in the 0-100 range.
type AssetProgressCallback func(assetID string, percentage uint8)

// AssetReadyCallback is called once all missing chunks for an asset are committed locally.
type AssetReadyCallback func(assetID string)

// WithAssetProgressCallback attaches a per-asset download progress callback to ctx.
func WithAssetProgressCallback(ctx context.Context, cb AssetProgressCallback) context.Context {
	if cb == nil {
		return ctx
	}
	return context.WithValue(ctx, assetProgressKey{}, cb)
}

func assetProgressFromContext(ctx context.Context) AssetProgressCallback {
	cb, ok := ctx.Value(assetProgressKey{}).(AssetProgressCallback)
	if !ok {
		return nil
	}
	return cb
}

// WithAssetReadyCallback attaches a callback fired when an asset has all chunks locally.
func WithAssetReadyCallback(ctx context.Context, cb AssetReadyCallback) context.Context {
	if cb == nil {
		return ctx
	}
	return context.WithValue(ctx, assetReadyKey{}, cb)
}

func assetReadyFromContext(ctx context.Context) AssetReadyCallback {
	cb, ok := ctx.Value(assetReadyKey{}).(AssetReadyCallback)
	if !ok {
		return nil
	}
	return cb
}

type assetChunkRef struct {
	assetIdx int
	count    int
}

type assetDownloadTracker struct {
	mu               sync.Mutex
	cb               AssetProgressCallback
	onReady          AssetReadyCallback
	assetIDs         []string
	totalBytes       []int64
	receivedBytes    []int64
	lastPct          []uint8
	remainingMissing []int
	readyEmitted     []bool
	missingSet       map[string]bool
	seenChunks       map[string]bool
	chunkRefs        map[string][]assetChunkRef
}

func newAssetDownloadTracker(
	checkpoints []models.Checkpoint,
	missingSet map[string]bool,
	cb AssetProgressCallback,
	onReady AssetReadyCallback,
) *assetDownloadTracker {
	if (cb == nil && onReady == nil) || len(checkpoints) == 0 {
		return nil
	}
	tracker := &assetDownloadTracker{
		cb:         cb,
		onReady:    onReady,
		missingSet: missingSet,
		seenChunks: make(map[string]bool, len(missingSet)),
		chunkRefs:  make(map[string][]assetChunkRef),
	}
	indexByAsset := make(map[string]int, len(checkpoints))
	missingByAsset := make([]map[string]bool, 0, len(checkpoints))

	for _, checkpoint := range checkpoints {
		assetIdx, exists := indexByAsset[checkpoint.AssetId]
		if !exists {
			assetIdx = len(tracker.assetIDs)
			indexByAsset[checkpoint.AssetId] = assetIdx
			tracker.assetIDs = append(tracker.assetIDs, checkpoint.AssetId)
			tracker.totalBytes = append(tracker.totalBytes, 0)
			tracker.receivedBytes = append(tracker.receivedBytes, 0)
			tracker.lastPct = append(tracker.lastPct, unsetProgressSentinel)
			tracker.remainingMissing = append(tracker.remainingMissing, 0)
			tracker.readyEmitted = append(tracker.readyEmitted, false)
			missingByAsset = append(missingByAsset, make(map[string]bool))
		}
		tracker.totalBytes[assetIdx] += int64(checkpoint.FileSize)

		counts := make(map[string]int)
		for _, hash := range strings.Split(checkpoint.Chunks, ",") {
			if hash == "" {
				continue
			}
			counts[hash]++
			if missingSet[hash] {
				missingByAsset[assetIdx][hash] = true
			}
		}
		for hash, count := range counts {
			tracker.chunkRefs[hash] = append(tracker.chunkRefs[hash], assetChunkRef{
				assetIdx: assetIdx,
				count:    count,
			})
		}
	}

	var initialProgress []string
	var initialReady []string
	for assetIdx, assetID := range tracker.assetIDs {
		tracker.remainingMissing[assetIdx] = len(missingByAsset[assetIdx])
		if tracker.remainingMissing[assetIdx] == 0 {
			tracker.readyEmitted[assetIdx] = true
			tracker.lastPct[assetIdx] = maxDownloadPercentage
			initialProgress = append(initialProgress, assetID)
			initialReady = append(initialReady, assetID)
			continue
		}
		if tracker.totalBytes[assetIdx] <= 0 {
			tracker.lastPct[assetIdx] = maxDownloadPercentage
			initialProgress = append(initialProgress, assetID)
		}
	}

	if tracker.cb != nil {
		for _, assetID := range initialProgress {
			tracker.cb(assetID, maxDownloadPercentage)
		}
	}
	if tracker.onReady != nil {
		for _, assetID := range initialReady {
			tracker.onReady(assetID)
		}
	}
	return tracker
}

func (t *assetDownloadTracker) observeChunk(hash string, size int) {
	if t == nil {
		return
	}
	refs := t.chunkRefs[hash]
	if len(refs) == 0 {
		return
	}
	type progressUpdate struct {
		assetID string
		pct     uint8
	}
	var progressUpdates []progressUpdate
	var readyList []string

	t.mu.Lock()
	if t.seenChunks[hash] {
		t.mu.Unlock()
		return
	}
	t.seenChunks[hash] = true
	isNewMissing := t.missingSet[hash]
	for _, ref := range refs {
		if size > 0 {
			total := t.totalBytes[ref.assetIdx]
			received := t.receivedBytes[ref.assetIdx] + int64(size)*int64(ref.count)
			if total > 0 && received > total {
				received = total
			}
			t.receivedBytes[ref.assetIdx] = received

			var pct uint8 = maxDownloadPercentage
			if total > 0 {
				computed := received * maxDownloadPercentage / total
				if computed < 0 {
					computed = 0
				} else if computed > maxDownloadPercentage {
					computed = maxDownloadPercentage
				}
				pct = uint8(computed)
			}
			if t.cb != nil && pct != t.lastPct[ref.assetIdx] {
				t.lastPct[ref.assetIdx] = pct
				progressUpdates = append(progressUpdates, progressUpdate{assetID: t.assetIDs[ref.assetIdx], pct: pct})
			}
		}

		if isNewMissing && t.remainingMissing[ref.assetIdx] > 0 {
			t.remainingMissing[ref.assetIdx]--
		}
		if t.remainingMissing[ref.assetIdx] == 0 && !t.readyEmitted[ref.assetIdx] {
			t.readyEmitted[ref.assetIdx] = true
			if t.cb != nil && t.lastPct[ref.assetIdx] != maxDownloadPercentage {
				t.lastPct[ref.assetIdx] = maxDownloadPercentage
				progressUpdates = append(progressUpdates, progressUpdate{assetID: t.assetIDs[ref.assetIdx], pct: maxDownloadPercentage})
			}
			readyList = append(readyList, t.assetIDs[ref.assetIdx])
		}
	}
	t.mu.Unlock()

	if t.cb != nil {
		for _, item := range progressUpdates {
			t.cb(item.assetID, item.pct)
		}
	}
	if t.onReady != nil {
		for _, assetID := range readyList {
			t.onReady(assetID)
		}
	}
}

func (t *assetDownloadTracker) finishDownload() {
	if t == nil {
		return
	}
	var progressUpdates []string
	var readyList []string

	t.mu.Lock()
	for i, assetID := range t.assetIDs {
		if t.lastPct[i] != maxDownloadPercentage {
			t.lastPct[i] = maxDownloadPercentage
			progressUpdates = append(progressUpdates, assetID)
		}
		if !t.readyEmitted[i] {
			t.readyEmitted[i] = true
			readyList = append(readyList, assetID)
		}
	}
	t.mu.Unlock()

	if t.cb != nil {
		for _, assetID := range progressUpdates {
			t.cb(assetID, maxDownloadPercentage)
		}
	}
	if t.onReady != nil {
		for _, assetID := range readyList {
			t.onReady(assetID)
		}
	}
}

func buildMissingSet(missingChunks []string) map[string]bool {
	missingSet := make(map[string]bool, len(missingChunks))
	for _, hash := range missingChunks {
		missingSet[hash] = true
	}
	return missingSet
}
