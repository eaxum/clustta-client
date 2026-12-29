package bridgeclient

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientAttachesHeadersAndPreservesAPIErrors(t *testing.T) {
	var gotAuth, gotStudio, gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotStudio = r.Header.Get("X-Clustta-Studio")
		gotKey = r.Header.Get("Idempotency-Key")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"source file changed","error_code":"source_file_changed","retryable":true}`))
	}))
	defer srv.Close()

	client := New(Config{BaseURL: srv.URL, Token: "tok-123", Studio: "Eaxum Creative"})
	err := client.PostJSON(context.Background(), "/v1/projects/p1/assets", map[string]any{"filePath": "a.blend"}, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T: %v", err, err)
	}
	if gotAuth != "Bearer tok-123" || gotStudio != "Eaxum Creative" || gotKey == "" {
		t.Fatalf("unexpected headers: auth=%q studio=%q key=%q", gotAuth, gotStudio, gotKey)
	}
	if apiErr.ErrorCode != "source_file_changed" || !apiErr.Retryable || apiErr.StatusCode != http.StatusConflict {
		t.Fatalf("unexpected apiErr: %#v", apiErr)
	}
}

func TestWaitJobPollsAndCancelsOnContextCancel(t *testing.T) {
	var cancelled atomic.Bool
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/v1/jobs/j1/cancel" {
			cancelled.Store(true)
			w.WriteHeader(http.StatusOK)
			return
		}
		polls.Add(1)
		_ = json.NewEncoder(w).Encode(Job{ID: "j1", Status: "running", Stage: "Working", Progress: 40})
	}))
	defer srv.Close()

	client := New(Config{BaseURL: srv.URL, Token: "tok"})
	ctx, cancel := context.WithTimeout(context.Background(), 220*time.Millisecond)
	defer cancel()
	_, err := client.WaitJob(ctx, "j1", nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}
	if !cancelled.Load() {
		t.Fatal("expected CancelJob to be called when context was cancelled")
	}
	if polls.Load() == 0 {
		t.Fatal("expected at least one job poll")
	}
}

func TestEnsureRunningFailsFastWithoutAutoStart(t *testing.T) {
	client := New(Config{BaseURL: "http://127.0.0.1:1", Token: "tok", AutoStart: false})
	err := client.EnsureRunning(context.Background())
	if err == nil {
		t.Fatal("expected error when bridge is unreachable and AutoStart=false")
	}
}
