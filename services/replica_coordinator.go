package services

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math/rand"
	"net/http"
	"strings"
	"sync"
	"time"

	"clustta/internal/auth_service"
	"clustta/internal/constants"
	projectindex "clustta/internal/project_index"
	"clustta/internal/projecthttp"
	"clustta/internal/repository"
	"clustta/internal/repository/sync_service/update"
	"clustta/internal/transfer"
	"clustta/internal/utils"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	sseReconnectBase       = 1 * time.Second
	sseReconnectMax        = 30 * time.Second
	sseConnectedReconcile  = 60 * time.Second
	sseFallbackPollEvery   = 5 * time.Second
	sseReadTimeoutBuffer   = 45 * time.Second
	replicaUpdatedEvent    = "replica-updated"
	replicaAuthNeededEvent = "replica-auth-required"
	replicaRevokedEvent    = "replica-access-revoked"
)

type replicaJobKey struct {
	canonicalPath string
	remoteURL     string
	projectID     string
	accountID     string
	bearerToken   string
	activationGen int64
}

type replicaEntry struct {
	key     replicaJobKey
	running bool
	pending bool
	cancel  context.CancelFunc
}

type replicaCoordinator struct {
	mu          sync.Mutex
	activeKey   replicaJobKey
	active      bool
	streamStop  context.CancelFunc
	entries     map[string]*replicaEntry
	eventEmitFn func(name string, data any)
}

var defaultReplicaCoordinator = &replicaCoordinator{
	entries: map[string]*replicaEntry{},
}

func (c *replicaCoordinator) emit(name string, data any) {
	if c.eventEmitFn != nil {
		c.eventEmitFn(name, data)
		return
	}
	if app := application.Get(); app != nil {
		app.Event.Emit(name, data)
	}
}

// StartReplicaWatch activates one SSE/polling watcher for the active remote project.
// Switching projects, signing out, or going offline cancels the previous watcher.
func (s *SyncService) StartReplicaWatch(projectPath, remoteURL, projectID string) error {
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}
	canonical, err := transfer.CanonicalProject(projectPath)
	if err != nil {
		return err
	}
	defaultReplicaCoordinator.startWatch(canonical, remoteURL, projectID, user.Id, auth_service.GetActiveBearerToken())
	return nil
}

// StopReplicaWatch cancels the active SSE subscription and any in-flight background fetch.
func (s *SyncService) StopReplicaWatch() {
	defaultReplicaCoordinator.stopWatch()
}

// TriggerReplicaRefresh schedules a coalesced background metadata update for the project.
func (s *SyncService) TriggerReplicaRefresh(projectPath, remoteURL, projectID string) error {
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}
	canonical, err := transfer.CanonicalProject(projectPath)
	if err != nil {
		return err
	}
	defaultReplicaCoordinator.schedule(replicaJobKey{
		canonicalPath: canonical,
		remoteURL:     remoteURL,
		projectID:     projectID,
		accountID:     user.Id,
		bearerToken:   auth_service.GetActiveBearerToken(),
		activationGen: defaultReplicaCoordinator.currentActivationGen(),
	})
	return nil
}

func (c *replicaCoordinator) currentActivationGen() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.activeKey.activationGen
}

func (c *replicaCoordinator) startWatch(canonicalPath, remoteURL, projectID, accountID, bearerToken string) {
	c.mu.Lock()
	if c.streamStop != nil {
		c.streamStop()
		c.streamStop = nil
	}
	for _, entry := range c.entries {
		if entry.cancel != nil {
			entry.cancel()
		}
	}
	nextGen := c.activeKey.activationGen + 1
	key := replicaJobKey{
		canonicalPath: canonicalPath,
		remoteURL:     remoteURL,
		projectID:     projectID,
		accountID:     accountID,
		bearerToken:   bearerToken,
		activationGen: nextGen,
	}
	c.activeKey = key
	c.active = true
	watchCtx, stop := context.WithCancel(context.Background())
	c.streamStop = stop
	c.mu.Unlock()

	c.schedule(key)
	go c.runStreamLoop(watchCtx, key)
}

func (c *replicaCoordinator) stopWatch() {
	c.mu.Lock()
	c.active = false
	c.activeKey.activationGen++
	if c.streamStop != nil {
		c.streamStop()
		c.streamStop = nil
	}
	for _, entry := range c.entries {
		if entry.cancel != nil {
			entry.cancel()
		}
	}
	c.mu.Unlock()
}

func (c *replicaCoordinator) isCurrent(key replicaJobKey) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.active && c.activeKey == key
}

func (c *replicaCoordinator) schedule(key replicaJobKey) {
	c.mu.Lock()
	entry := c.entries[key.canonicalPath]
	if entry == nil {
		entry = &replicaEntry{key: key}
		c.entries[key.canonicalPath] = entry
	}
	if entry.running {
		entry.key = key
		entry.pending = true
		c.mu.Unlock()
		return
	}
	entry.key = key
	entry.running = true
	entry.pending = false
	runCtx, cancel := context.WithCancel(context.Background())
	entry.cancel = cancel
	c.mu.Unlock()

	go c.runJob(runCtx, entry, key)
}

func (c *replicaCoordinator) runJob(ctx context.Context, entry *replicaEntry, key replicaJobKey) {
	defer func() {
		c.mu.Lock()
		next := entry.pending && c.active && c.activeKey == entry.key
		nextKey := entry.key
		entry.running = false
		entry.pending = false
		entry.cancel = nil
		c.mu.Unlock()
		if next {
			c.schedule(nextKey)
		}
	}()

	// Capture local token and replica generation before network I/O.
	capturedToken, capturedGen, err := readLocalReplicaMarker(key.canonicalPath, key.accountID, key.projectID)
	if err != nil {
		log.Printf("replica coordinator: read marker failed: %v", err)
		return
	}
	result, busy, syncErr := update.SyncProjectOnce(ctx, key.canonicalPath, key.remoteURL, key.accountID, update.SyncOptions{
		BearerToken:   key.bearerToken,
		ExpectedToken: capturedToken,
		ExpectedGen:   capturedGen,
		Admit:         transfer.Background,
		ShouldApply:   func() bool { return c.isCurrent(key) },
	})
	if busy {
		return
	}
	if syncErr != nil {
		switch {
		case errors.Is(syncErr, update.ErrUnauthorized):
			c.emit(replicaAuthNeededEvent, map[string]any{"project_id": key.projectID})
		case errors.Is(syncErr, update.ErrAccessRevoked):
			c.handleAccessRevoked(key)
		case errors.Is(syncErr, update.ErrStaleReplica):
			c.mu.Lock()
			entry.pending = true
			c.mu.Unlock()
		}
		return
	}
	if result.Applied {
		projectindex.NotifyPowerSearchChanged()
		c.emit(replicaUpdatedEvent, map[string]any{
			"project_path": key.canonicalPath,
			"project_id":   key.projectID,
			"sync_token":   result.SyncToken,
			"conflicts":    result.Conflicts,
			"deferred":     result.Deferred,
		})
	}
}

// UpdateProjectContext runs one cancellable metadata-only refresh with revocation checks.
func UpdateProjectContext(ctx context.Context, projectPath, remoteURL string) error {
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}
	canonical, err := transfer.CanonicalProject(projectPath)
	if err != nil {
		return err
	}
	if dbConn, oerr := utils.OpenDbReadOnly(canonical); oerr == nil {
		if tx, berr := dbConn.Beginx(); berr == nil {
			_, revoked, _ := repository.ReplicaVisibilityScope(tx, user.Id)
			_ = tx.Rollback()
			dbConn.Close()
			if revoked {
				return update.ErrAccessRevoked
			}
		} else {
			dbConn.Close()
		}
	}
	_, err = update.UpdateProjectWithResult(ctx, canonical, remoteURL, user.Id)
	return err
}

func (c *replicaCoordinator) handleAccessRevoked(key replicaJobKey) {
	if dbConn, err := utils.OpenDb(key.canonicalPath); err == nil {
		if tx, berr := dbConn.Beginx(); berr == nil {
			if err := update.SetAccessRevoked(tx, key.accountID, key.projectID, true); err == nil {
				_ = tx.Commit()
			} else {
				_ = tx.Rollback()
			}
		}
		dbConn.Close()
	}
	c.emit(replicaRevokedEvent, map[string]any{
		"project_path": key.canonicalPath,
		"project_id":   key.projectID,
	})
}

func readLocalReplicaMarker(projectPath, accountID, projectID string) (string, int64, error) {
	dbConn, err := utils.OpenDbReadOnly(projectPath)
	if err != nil {
		return "", 0, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return "", 0, err
	}
	defer tx.Rollback()
	token, err := utils.GetProjectSyncToken(tx)
	if err != nil {
		return "", 0, err
	}
	state, _, err := update.LoadReplicaState(tx, accountID, projectID)
	if err != nil {
		return "", 0, err
	}
	return token, state.ReplicaGeneration, nil
}

func (c *replicaCoordinator) runStreamLoop(ctx context.Context, key replicaJobKey) {
	backoff := sseReconnectBase
	for ctx.Err() == nil && c.isCurrent(key) {
		delivered, err := c.consumeSSE(ctx, key)
		if delivered {
			backoff = sseReconnectBase
		}
		if ctx.Err() != nil || !c.isCurrent(key) {
			return
		}
		if errors.Is(err, update.ErrUnauthorized) {
			c.emit(replicaAuthNeededEvent, map[string]any{"project_id": key.projectID})
			return
		}
		if errors.Is(err, update.ErrAccessRevoked) {
			c.handleAccessRevoked(key)
			return
		}
		// Fallback polling wait with bounded exponential backoff and jitter.
		sleep := backoff + time.Duration(rand.Int63n(int64(backoff/4+1)))
		if errors.Is(err, update.ErrUnsupportedRoute) {
			sleep = sseFallbackPollEvery
		}
		timer := time.NewTimer(sleep)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		c.schedule(key)
		if !errors.Is(err, update.ErrUnsupportedRoute) {
			backoff *= 2
			if backoff > sseReconnectMax {
				backoff = sseReconnectMax
			}
		}
	}
}

func (c *replicaCoordinator) consumeSSE(ctx context.Context, key replicaJobKey) (bool, error) {
	eventsURL, err := update.SyncEventsURL(key.remoteURL)
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, eventsURL, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Clustta-Agent", constants.USER_AGENT)
	auth_service.AttachSpecificBearerToken(req, key.bearerToken)

	// No fixed client timeout; rely on request context and periodic reconciliation.
	resp, err := projecthttp.New(&http.Client{}).Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return false, update.ErrUnauthorized
	case http.StatusForbidden:
		return false, update.ErrAccessRevoked
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return false, update.ErrUnsupportedRoute
	case http.StatusOK:
	default:
		return false, errors.New("sse stream rejected")
	}

	reconcileStop := make(chan struct{})
	defer close(reconcileStop)
	go func() {
		ticker := time.NewTicker(sseConnectedReconcile)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-reconcileStop:
				return
			case <-ticker.C:
				c.schedule(key)
			}
		}
	}()

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 8192), 64<<10)
	var eventName string
	var dataLines []string
	delivered := false
	for scanner.Scan() {
		if ctx.Err() != nil {
			return delivered, ctx.Err()
		}
		line := scanner.Text()
		if line == "" {
			if eventName == "sync-token" && len(dataLines) > 0 {
				var payload struct {
					SyncToken string `json:"sync_token"`
				}
				if json.Unmarshal([]byte(strings.Join(dataLines, "\n")), &payload) == nil && payload.SyncToken != "" {
					delivered = true
					c.schedule(key)
				}
			}
			eventName = ""
			dataLines = dataLines[:0]
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "event:") {
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		} else if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return delivered, err
	}
	return delivered, io.EOF
}
