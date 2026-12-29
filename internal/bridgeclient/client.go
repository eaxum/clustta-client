package bridgeclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"clustta/internal/bridge"
	"github.com/google/uuid"
)

const (
	EnvBridgeURL   = "CLUSTTA_BRIDGE_URL"
	EnvBridgeToken = "CLUSTTA_BRIDGE_TOKEN"

	defaultPollInterval = 150 * time.Millisecond
	autoStartTimeout    = 6 * time.Second
)

type Config struct {
	BaseURL    string
	Token      string
	Studio     string
	AutoStart  bool
	HTTPClient *http.Client
	OnNotice   func(string)
}

type Client struct {
	BaseURL    string
	Token      string
	Studio     string
	AutoStart  bool
	HTTPClient *http.Client
	OnNotice   func(string)
}

type APIError struct {
	StatusCode int    `json:"-"`
	Message    string `json:"error"`
	ErrorCode  string `json:"error_code,omitempty"`
	Retryable  bool   `json:"retryable,omitempty"`
}

func (e *APIError) Error() string {
	if e.ErrorCode != "" {
		return fmt.Sprintf("bridge error (%d, %s): %s", e.StatusCode, e.ErrorCode, e.Message)
	}
	return fmt.Sprintf("bridge error (%d): %s", e.StatusCode, e.Message)
}

type Job struct {
	ID        string          `json:"id"`
	Kind      string          `json:"kind"`
	Status    string          `json:"status"`
	Stage     string          `json:"stage"`
	Progress  int             `json:"progress"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     string          `json:"error,omitempty"`
	ErrorCode string          `json:"error_code,omitempty"`
	Retryable bool            `json:"retryable,omitempty"`
}

func New(cfg Config) *Client {
	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" {
		baseURL = strings.TrimSpace(os.Getenv(EnvBridgeURL))
	}
	if baseURL == "" {
		baseURL = "http://" + bridge.DefaultAddress
	}
	baseURL = strings.TrimRight(baseURL, "/")

	token := strings.TrimSpace(cfg.Token)
	if token == "" {
		token = strings.TrimSpace(os.Getenv(EnvBridgeToken))
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 2 * time.Minute}
	}
	return &Client{
		BaseURL:    baseURL,
		Token:      token,
		Studio:     strings.TrimSpace(cfg.Studio),
		AutoStart:  cfg.AutoStart,
		HTTPClient: httpClient,
		OnNotice:   cfg.OnNotice,
	}
}

func (c *Client) loadToken() error {
	if c.Token != "" {
		return nil
	}
	if env := strings.TrimSpace(os.Getenv(EnvBridgeToken)); env != "" {
		c.Token = env
		return nil
	}
	tokenPath, err := bridge.BridgeTokenPath()
	if err != nil {
		return fmt.Errorf("locate bridge token: %w", err)
	}
	data, err := os.ReadFile(tokenPath)
	if err != nil {
		return fmt.Errorf("read bridge token at %s: %w", tokenPath, err)
	}
	c.Token = strings.TrimSpace(string(data))
	if c.Token == "" {
		return fmt.Errorf("bridge token file %s is empty", tokenPath)
	}
	return nil
}

// Health probes the Bridge /health endpoint without authentication.
func (c *Client) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/health", nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bridge health returned %d", resp.StatusCode)
	}
	return nil
}

// EnsureRunning verifies Bridge is reachable and optionally auto-spawns a
// detached headless bridge process (`<self> bridge serve`).
func (c *Client) EnsureRunning(ctx context.Context) error {
	probeCtx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	err := c.Health(probeCtx)
	cancel()
	if err == nil {
		return c.loadToken()
	}
	if !c.AutoStart {
		return errors.New("Clustta Bridge is not running; start Clustta Desktop or run 'clst bridge start'")
	}
	if c.OnNotice != nil {
		c.OnNotice("Starting headless Clustta Bridge...")
	}
	if err := spawnHeadlessBridge(); err != nil {
		return fmt.Errorf("auto-start headless bridge: %w", err)
	}
	deadline := time.Now().Add(autoStartTimeout)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
		checkCtx, checkCancel := context.WithTimeout(ctx, 500*time.Millisecond)
		healthErr := c.Health(checkCtx)
		checkCancel()
		if healthErr == nil {
			if tokErr := c.loadToken(); tokErr == nil {
				return nil
			}
		}
	}
	return errors.New("timed out waiting for headless Clustta Bridge to start")
}

func spawnHeadlessBridge() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "bridge", "serve")
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Start()
}

// DoJSON sends an authenticated JSON request to Bridge.
func (c *Client) DoJSON(ctx context.Context, method, path string, body any, out any, idempotencyKey string) error {
	if err := c.loadToken(); err != nil {
		return err
	}
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Studio != "" {
		req.Header.Set("X-Clustta-Studio", c.Studio)
	}
	if method == http.MethodPost || method == http.MethodDelete {
		if idempotencyKey == "" {
			idempotencyKey = uuid.NewString()
		}
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		apiErr := &APIError{StatusCode: resp.StatusCode, Message: strings.TrimSpace(string(raw))}
		_ = json.Unmarshal(raw, apiErr)
		if apiErr.Message == "" {
			apiErr.Message = http.StatusText(resp.StatusCode)
		}
		return apiErr
	}
	if out == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (c *Client) GetJSON(ctx context.Context, path string, out any) error {
	return c.DoJSON(ctx, http.MethodGet, path, nil, out, "")
}

func (c *Client) PostJSON(ctx context.Context, path string, body any, out any) error {
	return c.DoJSON(ctx, http.MethodPost, path, body, out, "")
}

func (c *Client) GetJob(ctx context.Context, jobID string) (Job, error) {
	var job Job
	err := c.GetJSON(ctx, "/v1/jobs/"+url.PathEscape(jobID), &job)
	return job, err
}

func (c *Client) CancelJob(ctx context.Context, jobID string) error {
	return c.PostJSON(ctx, "/v1/jobs/"+url.PathEscape(jobID)+"/cancel", map[string]any{}, nil)
}

// WaitJob polls a Bridge async job until completion and cancels it if ctx is cancelled.
func (c *Client) WaitJob(ctx context.Context, jobID string, onProgress func(stage string, progress int)) (Job, error) {
	ticker := time.NewTicker(defaultPollInterval)
	defer ticker.Stop()

	lastProgress := -1
	lastStage := ""
	for {
		job, err := c.GetJob(ctx, jobID)
		if err != nil {
			if ctx.Err() != nil {
				cancelCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				_ = c.CancelJob(cancelCtx, jobID)
				cancel()
			}
			return Job{}, err
		}
		if onProgress != nil && (job.Progress != lastProgress || job.Stage != lastStage) {
			lastProgress = job.Progress
			lastStage = job.Stage
			onProgress(job.Stage, job.Progress)
		}
		switch strings.ToLower(job.Status) {
		case "completed", "done", "succeeded":
			return job, nil
		case "failed", "error":
			return job, &APIError{
				StatusCode: http.StatusInternalServerError,
				Message:    job.Error,
				ErrorCode:  job.ErrorCode,
				Retryable:  job.Retryable,
			}
		case "cancelled", "canceled":
			return job, errors.New("job cancelled")
		}
		select {
		case <-ctx.Done():
			cancelCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = c.CancelJob(cancelCtx, jobID)
			cancel()
			return job, ctx.Err()
		case <-ticker.C:
		}
	}
}

// PostJob starts an async Bridge job and waits for completion.
func (c *Client) PostJob(ctx context.Context, path string, body any, onProgress func(string, int)) (Job, error) {
	var job Job
	if err := c.PostJSON(ctx, path, body, &job); err != nil {
		return Job{}, err
	}
	if job.ID == "" {
		return job, nil
	}
	return c.WaitJob(ctx, job.ID, onProgress)
}

func (c *Client) ResolveContext(ctx context.Context, filePath string) (map[string]any, error) {
	q := url.Values{}
	q.Set("filePath", filePath)
	var out map[string]any
	err := c.GetJSON(ctx, "/v1/context?"+q.Encode(), &out)
	return out, err
}

func (c *Client) ListStudios(ctx context.Context) ([]map[string]any, error) {
	var out []map[string]any
	err := c.GetJSON(ctx, "/v1/studios", &out)
	return out, err
}

func (c *Client) ListDCCs(ctx context.Context) ([]map[string]any, error) {
	var out []map[string]any
	err := c.GetJSON(ctx, "/v1/dccs", &out)
	return out, err
}

func (c *Client) Bootstrap(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	err := c.GetJSON(ctx, "/v1/bootstrap", &out)
	return out, err
}

func (c *Client) ListProjects(ctx context.Context) ([]map[string]any, error) {
	var out []map[string]any
	err := c.GetJSON(ctx, "/v1/projects", &out)
	return out, err
}

func (c *Client) CreateProject(ctx context.Context, studio, name string, onProgress func(string, int)) (Job, error) {
	body := map[string]any{"studio": studio, "name": name}
	return c.PostJob(ctx, "/v1/projects", body, onProgress)
}

func (c *Client) Workspace(ctx context.Context, projectID string) (map[string]any, error) {
	var out map[string]any
	err := c.GetJSON(ctx, "/v1/projects/"+url.PathEscape(projectID)+"/workspace", &out)
	return out, err
}

func (c *Client) WorkspaceAll(ctx context.Context, projectID string) (map[string]any, error) {
	var out map[string]any
	err := c.GetJSON(ctx, "/v1/projects/"+url.PathEscape(projectID)+"/workspace?assigned=false", &out)
	return out, err
}

func (c *Client) ListCommands(ctx context.Context) ([]map[string]any, error) {
	var out []map[string]any
	err := c.GetJSON(ctx, "/v1/commands", &out)
	return out, err
}

func (c *Client) RunCommand(ctx context.Context, projectID, name string, args map[string]any) (any, error) {
	var out any
	path := fmt.Sprintf("/v1/projects/%s/commands/%s/run", url.PathEscape(projectID), url.PathEscape(name))
	err := c.PostJSON(ctx, path, map[string]any{"args": args}, &out)
	return out, err
}

func (c *Client) PlanCommand(ctx context.Context, projectID, name string, args map[string]any) (map[string]any, error) {
	var out map[string]any
	path := fmt.Sprintf("/v1/projects/%s/commands/%s/plan", url.PathEscape(projectID), url.PathEscape(name))
	err := c.PostJSON(ctx, path, map[string]any{"args": args}, &out)
	return out, err
}

func (c *Client) ExecuteCommand(ctx context.Context, projectID, command, planID string, selectedKeys []string, syncAfter bool) (map[string]any, error) {
	var out map[string]any
	path := fmt.Sprintf("/v1/projects/%s/commands/execute", url.PathEscape(projectID))
	body := map[string]any{
		"command": command,
		"plan_id": planID,
		"sync":    syncAfter,
	}
	if len(selectedKeys) > 0 {
		body["selected_keys"] = selectedKeys
	}
	err := c.PostJSON(ctx, path, body, &out)
	return out, err
}
