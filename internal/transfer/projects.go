package transfer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

type projectGate struct {
	users     int
	exclusive bool
	bgActive  bool
	bgCancel  context.CancelFunc
	bgDone    chan struct{}
	fgWaiters int
	write     chan struct{}
	cleanup   func()
}

var projectMu sync.Mutex
var projects = map[string]*projectGate{}

type destinationLease struct {
	project string
	users   int
}

var destinations = map[string]*destinationLease{}
var removals = map[string]int{}

func ReserveDestination(project, directory string) (func(), error) {
	root, err := canonicalPath(directory)
	if err != nil {
		return nil, err
	}
	projectMu.Lock()
	defer projectMu.Unlock()
	for path := range removals {
		if pathsOverlap(path, root) {
			return nil, errors.New("files in this working directory are being removed")
		}
	}
	for path, lease := range destinations {
		if lease.project != project && pathsOverlap(path, root) {
			return nil, errors.New("another project is downloading into this working directory")
		}
	}
	lease := destinations[root]
	if lease == nil {
		lease = &destinationLease{project: project}
		destinations[root] = lease
	}
	lease.users++
	return func() {
		projectMu.Lock()
		defer projectMu.Unlock()
		lease.users--
		if lease.users == 0 {
			delete(destinations, root)
		}
	}, nil
}

func pathsOverlap(left, right string) bool {
	separator := string(filepath.Separator)
	return left == right || strings.HasPrefix(left, strings.TrimRight(right, separator)+separator) || strings.HasPrefix(right, strings.TrimRight(left, separator)+separator)
}

func Removal(path string) (func(), error) {
	resolved, err := canonicalPath(path)
	if err != nil {
		return nil, err
	}
	projectMu.Lock()
	defer projectMu.Unlock()
	for project, gate := range projects {
		if pathsOverlap(project, resolved) {
			_ = waitForBackgroundLocked(context.Background(), gate)
		}
	}
	for root := range destinations {
		if pathsOverlap(root, resolved) {
			return nil, errors.New("cannot remove files while this project has active transfers")
		}
	}
	for project, gate := range projects {
		if (gate.users > 0 || gate.exclusive) && pathsOverlap(project, resolved) {
			return nil, errors.New("cannot remove a project with active transfers")
		}
	}
	removals[resolved]++
	return func() {
		projectMu.Lock()
		defer projectMu.Unlock()
		removals[resolved]--
		if removals[resolved] == 0 {
			delete(removals, resolved)
		}
	}, nil
}

func CanonicalProject(path string) (string, error) { return canonicalPath(path) }

func canonicalPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	suffix := []string{}
	for {
		resolved, err := filepath.EvalSymlinks(absolute)
		if err == nil {
			for index := len(suffix) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, suffix[index])
			}
			if runtime.GOOS == "windows" {
				resolved = strings.ToLower(resolved)
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) || filepath.Dir(absolute) == absolute {
			return "", err
		}
		suffix = append(suffix, filepath.Base(absolute))
		absolute = filepath.Dir(absolute)
	}
}

func gateFor(path string) *projectGate {
	gate := projects[path]
	if gate == nil {
		gate = &projectGate{write: make(chan struct{}, 1)}
		projects[path] = gate
	}
	return gate
}

// Background acquires a low-priority reservation only when idle with no
// waiting foreground work. Returning ok=false tells the caller to defer.
func Background(parent context.Context, path string) (context.Context, func(), bool, error) {
	canonical, err := CanonicalProject(path)
	if err != nil {
		return nil, nil, false, err
	}
	projectMu.Lock()
	defer projectMu.Unlock()
	for removing := range removals {
		if pathsOverlap(removing, canonical) {
			return nil, nil, false, nil
		}
	}
	gate := gateFor(canonical)
	if gate.exclusive || gate.users > 0 || gate.fgWaiters > 0 || gate.bgActive {
		return nil, nil, false, nil
	}
	bgCtx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	gate.bgActive = true
	gate.bgCancel = cancel
	gate.bgDone = done
	var once sync.Once
	release := func() {
		once.Do(func() {
			cancel()
			projectMu.Lock()
			if gate.bgDone == done {
				gate.bgActive = false
				gate.bgCancel = nil
				gate.bgDone = nil
			}
			close(done)
			startCleanup(gate)
			projectMu.Unlock()
		})
	}
	return bgCtx, release, true, nil
}

// waitForBackgroundLocked cancels any active background job and waits for it
// to exit while keeping foreground priority atomic with projectMu held.
func waitForBackgroundLocked(ctx context.Context, gate *projectGate) error {
	for gate.bgActive {
		gate.fgWaiters++
		cancel := gate.bgCancel
		done := gate.bgDone
		projectMu.Unlock()

		if cancel != nil {
			cancel()
		}
		var waitErr error
		if done != nil {
			select {
			case <-done:
			case <-ctx.Done():
				waitErr = ctx.Err()
			}
		}

		projectMu.Lock()
		gate.fgWaiters--
		if waitErr != nil {
			startCleanup(gate)
			return waitErr
		}
	}
	return nil
}

// Enter keeps cleanup/exclusive writes out while an active or queued action reserves the project.
func Enter(path string) (func(), error) {
	projectMu.Lock()
	defer projectMu.Unlock()
	gate := gateFor(path)
	_ = waitForBackgroundLocked(context.Background(), gate)
	for removing := range removals {
		if pathsOverlap(removing, path) {
			return nil, errors.New("project files are being removed")
		}
	}
	if gate.exclusive {
		return nil, errors.New("project is busy; retry after the current operation finishes")
	}
	gate.users++
	return func() {
		projectMu.Lock()
		gate.users--
		startCleanup(gate)
		projectMu.Unlock()
	}, nil
}

func CleanupWhenIdle(path string, cleanup func()) {
	projectMu.Lock()
	defer projectMu.Unlock()
	gate := gateFor(path)
	gate.cleanup = cleanup
	startCleanup(gate)
}

func startCleanup(gate *projectGate) {
	if gate.users != 0 || gate.exclusive || gate.bgActive || gate.fgWaiters > 0 || gate.cleanup == nil {
		return
	}
	cleanup := gate.cleanup
	gate.cleanup = nil
	gate.exclusive = true
	go func() {
		cleanup()
		projectMu.Lock()
		gate.exclusive = false
		startCleanup(gate)
		projectMu.Unlock()
	}()
}

func Exclusive(path string) (func(), error) {
	canonical, err := CanonicalProject(path)
	if err != nil {
		return nil, err
	}
	projectMu.Lock()
	defer projectMu.Unlock()
	gate := gateFor(canonical)
	_ = waitForBackgroundLocked(context.Background(), gate)
	if gate.exclusive || gate.users != 0 {
		return nil, errors.New("project has active transfers; retry when they finish")
	}
	gate.exclusive = true
	return func() { projectMu.Lock(); gate.exclusive = false; projectMu.Unlock() }, nil
}

func Write(ctx context.Context, path string) (func(), error) {
	canonical, err := CanonicalProject(path)
	if err != nil {
		return nil, err
	}
	projectMu.Lock()
	gate := gateFor(canonical)
	if err := waitForBackgroundLocked(ctx, gate); err != nil {
		projectMu.Unlock()
		return nil, err
	}
	projectMu.Unlock()
	select {
	case gate.write <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-gate.write
			return nil, err
		}
		return func() { <-gate.write }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
