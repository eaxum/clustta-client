package services

import (
	"context"
	"sync"
	"sync/atomic"
)

type rebuildProgressFunc func(current, total int, name string)

type rebuildItemFunc func(ctx context.Context, assetID string, index, total int, report rebuildProgressFunc) error

// rebuildPipeline runs a single sequential rebuild worker alongside chunk downloads.
type rebuildPipeline struct {
	ctx         context.Context
	cancel      context.CancelFunc
	readyCh     chan string
	done        chan error
	downloading atomic.Bool

	mu       sync.Mutex
	closed   bool
	enqueued map[string]bool
}

func newRebuildPipeline(
	parent context.Context,
	total int,
	onOperationRebuild func(index, count, current, total int, name string),
	onAssetRebuild func(assetID string, current, total int),
	rebuildOne rebuildItemFunc,
) *rebuildPipeline {
	ctx, cancel := context.WithCancel(parent)
	capacity := total
	if capacity < 1 {
		capacity = 1
	}
	pipeline := &rebuildPipeline{
		ctx:      ctx,
		cancel:   cancel,
		readyCh:  make(chan string, capacity),
		done:     make(chan error, 1),
		enqueued: make(map[string]bool, total),
	}
	pipeline.downloading.Store(true)

	go func() {
		defer close(pipeline.done)
		index := 0
		for assetID := range pipeline.readyCh {
			if err := pipeline.ctx.Err(); err != nil {
				pipeline.done <- err
				return
			}
			currentIndex := index
			report := func(current, totalChunks int, name string) {
				if onAssetRebuild != nil {
					onAssetRebuild(assetID, current, totalChunks)
				}
				// Defer operation-wide rebuild bar updates until downloads finish to avoid flicker.
				if onOperationRebuild != nil && !pipeline.downloading.Load() {
					onOperationRebuild(currentIndex, total, current, totalChunks, name)
				}
			}
			if err := rebuildOne(pipeline.ctx, assetID, currentIndex, total, report); err != nil {
				pipeline.cancel()
				pipeline.done <- err
				return
			}
			index++
		}
		pipeline.done <- pipeline.ctx.Err()
	}()

	return pipeline
}

func (p *rebuildPipeline) enqueue(assetID string) {
	if assetID == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.enqueued[assetID] {
		return
	}
	p.enqueued[assetID] = true
	select {
	case p.readyCh <- assetID:
	case <-p.ctx.Done():
	}
}

func (p *rebuildPipeline) markDownloadDone() {
	p.downloading.Store(false)
}

func (p *rebuildPipeline) finish(remainingIDs []string) error {
	p.markDownloadDone()
	p.mu.Lock()
	if !p.closed {
		for _, assetID := range remainingIDs {
			if assetID == "" || p.enqueued[assetID] {
				continue
			}
			p.enqueued[assetID] = true
			select {
			case p.readyCh <- assetID:
			case <-p.ctx.Done():
			}
		}
		p.closed = true
		close(p.readyCh)
	}
	p.mu.Unlock()
	err := <-p.done
	p.cancel()
	return err
}

func (p *rebuildPipeline) abort() {
	p.cancel()
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		close(p.readyCh)
	}
	p.mu.Unlock()
	<-p.done
}
