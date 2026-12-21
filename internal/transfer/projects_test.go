package transfer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func receive[T any](t *testing.T, channel <-chan T) T {
	t.Helper()
	select {
	case value := <-channel:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for cleanup")
		var zero T
		return zero
	}
}

func TestProjectAdmissionAndDeferredCleanup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "project.clst")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	canonical, err := CanonicalProject(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := Enter(canonical)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Enter(canonical)
	if err != nil {
		t.Fatal(err)
	}
	if release, err := Exclusive(path); err == nil {
		release()
		t.Fatal("exclusive write admitted during downloads")
	}
	cleaned := make(chan bool, 1)
	CleanupWhenIdle(canonical, func() { cleaned <- true })
	first()
	select {
	case <-cleaned:
		t.Fatal("cleaned chunks while a queued action remained")
	default:
	}
	second()
	receive(t, cleaned)
}

func TestWorkingDirectoriesCannotOverlapAcrossProjects(t *testing.T) {
	directory := t.TempDir()
	release, err := ReserveDestination("project-a", directory)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if other, err := ReserveDestination("project-b", filepath.Join(directory, "nested")); err == nil {
		other()
		t.Fatal("overlapping destination admitted")
	}
	if other, err := ReserveDestination("project-a", directory); err != nil {
		t.Fatal(err)
	} else {
		other()
	}
	if remove, err := Removal(directory); err == nil {
		remove()
		t.Fatal("active working directory can be deleted")
	}
}

func TestWaitingWriteCanBeCancelled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "project.clst")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	release, err := Write(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if acquired, err := Write(ctx, path); err == nil {
		acquired()
		t.Fatal("cancelled writer acquired the lock")
	}
}

func TestBackgroundReservationPreemptedByForeground(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proj.clst")

	bgCtx, releaseBg, ok, err := Background(context.Background(), path)
	if err != nil || !ok {
		t.Fatalf("expected background admission, got ok=%v err=%v", ok, err)
	}

	// Second concurrent background request defers.
	if _, _, secondOK, err := Background(context.Background(), path); err != nil || secondOK {
		t.Fatalf("expected second background call deferred, got ok=%v err=%v", secondOK, err)
	}

	fgAcquired := make(chan func(), 1)
	go func() {
		releaseFg, fgErr := Exclusive(path)
		if fgErr != nil {
			t.Errorf("foreground exclusive failed: %v", fgErr)
			return
		}
		fgAcquired <- releaseFg
	}()

	select {
	case <-bgCtx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("background context was not cancelled by waiting foreground op")
	}

	releaseBg()

	select {
	case releaseFg := <-fgAcquired:
		// While foreground holds exclusive, background defers.
		if _, _, busyOK, err := Background(context.Background(), path); err != nil || busyOK {
			t.Fatalf("expected background deferred under foreground lock, got ok=%v err=%v", busyOK, err)
		}
		releaseFg()
	case <-time.After(2 * time.Second):
		t.Fatal("foreground operation did not acquire lock after background exit")
	}
}

func TestWriteAndRemovalPreemptBackgroundAndWriteWaitCancels(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proj.clst")

	bgCtx, releaseBg, ok, err := Background(context.Background(), path)
	if err != nil || !ok {
		t.Fatalf("expected background admission, got ok=%v err=%v", ok, err)
	}
	// Cancelled Write waiting on background exits immediately with context error.
	waitCtx, cancelWait := context.WithCancel(context.Background())
	writeErrCh := make(chan error, 1)
	go func() {
		rel, werr := Write(waitCtx, path)
		if rel != nil {
			rel()
		}
		writeErrCh <- werr
	}()
	select {
	case <-bgCtx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("Write did not preempt active background reservation")
	}
	cancelWait()
	if werr := receive(t, writeErrCh); werr == nil {
		t.Fatal("expected cancelled Write to return error")
	}
	releaseBg()

	// Removal preempts active background reservation.
	bgCtx2, releaseBg2, ok, err := Background(context.Background(), path)
	if err != nil || !ok {
		t.Fatalf("expected second background admission, got ok=%v err=%v", ok, err)
	}
	remCh := make(chan func(), 1)
	go func() {
		rel, rerr := Removal(path)
		if rerr != nil {
			t.Errorf("Removal failed: %v", rerr)
			return
		}
		remCh <- rel
	}()
	select {
	case <-bgCtx2.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("Removal did not preempt active background reservation")
	}
	releaseBg2()
	relRem := receive(t, remCh)
	relRem()
}
