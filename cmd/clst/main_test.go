package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseGlobalFlags(t *testing.T) {
	opts, rest, err := parseGlobalFlags([]string{"--json", "--studio", "Eaxum Creative", "--project=p-1", "--no-autostart", "studios", "list"})
	if err != nil {
		t.Fatalf("parseGlobalFlags: %v", err)
	}
	if !opts.jsonOutput || !opts.noAutoStart || opts.studio != "Eaxum Creative" || opts.project != "p-1" {
		t.Fatalf("unexpected opts: %#v", opts)
	}
	if len(rest) != 2 || rest[0] != "studios" || rest[1] != "list" {
		t.Fatalf("unexpected rest: %#v", rest)
	}
}

func TestRunStudiosListJSONAndBatchDryRun(t *testing.T) {
	var executed bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/health":
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case "/v1/studios":
			_, _ = w.Write([]byte(`[{"id":"s1","name":"Eaxum Creative"}]`))
		case "/v1/projects/p1/commands/batch_rename/plan":
			_, _ = w.Write([]byte(`{"plan_id":"plan-1","command":"batch_rename","changes":[]}`))
		case "/v1/projects/p1/commands/execute":
			executed = true
			_, _ = w.Write([]byte(`{"plan_id":"plan-1","applied":1}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	t.Setenv("CLUSTTA_BRIDGE_URL", srv.URL)
	t.Setenv("CLUSTTA_BRIDGE_TOKEN", "test-tok")

	var out, errBuf bytes.Buffer
	if err := run(context.Background(), []string{"--json", "--no-autostart", "studios", "list"}, &out, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("studios list: %v", err)
	}
	var studios []map[string]any
	if err := json.Unmarshal(out.Bytes(), &studios); err != nil {
		t.Fatalf("invalid JSON stdout: %v (%s)", err, out.String())
	}
	if len(studios) != 1 || studios[0]["name"] != "Eaxum Creative" {
		t.Fatalf("unexpected studios: %#v", studios)
	}

	out.Reset()
	errBuf.Reset()
	if err := run(context.Background(), []string{"--json", "--no-autostart", "--project", "p1", "batch", "batch_rename", "--dry-run", "--args", `{"scope":{"source":"project"}}`}, &out, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("batch dry-run: %v", err)
	}
	if executed {
		t.Fatal("expected --dry-run not to call /execute")
	}
	if !strings.Contains(out.String(), `"plan_id": "plan-1"`) {
		t.Fatalf("expected plan_id in output, got: %s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if err := run(context.Background(), []string{"--no-autostart", "studios", "list"}, &out, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("human studios list: %v", err)
	}
	human := out.String()
	if !strings.Contains(human, "NAME") || !strings.Contains(human, "Eaxum Creative") || strings.Contains(human, "{") {
		t.Fatalf("expected human table output without JSON braces, got: %s", human)
	}
}

func TestRemainingCommandsHumanFormatAndJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/health":
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case "/v1/projects/p1/assets/a1/checkpoints":
			_, _ = w.Write([]byte(`[{"id":"2ce7009c-d721-48d3-a3e8-87e0613d5ce7","comment":"Initial court","created_at":"2026-12-28T17:39:01Z","file_size":127939,"is_downloaded":true}]`))
		case "/v1/projects/p1/assets/a1/dependencies":
			_, _ = w.Write([]byte(`[{"id":"edge-12345678","dependency_id":"dep-1","dependency_name":"ball.blend","resolution_mode":"floating"}]`))
		case "/v1/projects/p1/commands/query_entities/run":
			_, _ = w.Write([]byte(`{"entities":[{"type":"asset","name":"court.blend","path":"court.blend","metadata":{"status":"WIP"}}]}`))
		case "/v1/projects/p1/assets/a1/sync", "/v1/jobs/job-1":
			_, _ = w.Write([]byte(`{"id":"job-1","status":"completed","result":{}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	t.Setenv("CLUSTTA_BRIDGE_URL", srv.URL)
	t.Setenv("CLUSTTA_BRIDGE_TOKEN", "test-tok")

	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"--no-autostart", "--project", "p1", "history", "a1"}, []string{"ID", "2ce7009c", "125 KB", "Initial court"}},
		{[]string{"--no-autostart", "--project", "p1", "deps", "list", "a1"}, []string{"DEPENDENCY", "ball.blend", "floating"}},
		{[]string{"--no-autostart", "--project", "p1", "query"}, []string{"TYPE", "court.blend", "WIP"}},
		{[]string{"--no-autostart", "--project", "p1", "sync", "a1"}, []string{"Synced asset."}},
	}
	for _, tc := range cases {
		var out, errBuf bytes.Buffer
		if err := run(context.Background(), tc.args, &out, &errBuf, strings.NewReader("")); err != nil {
			t.Fatalf("%v failed: %v", tc.args, err)
		}
		got := out.String()
		if strings.Contains(got, "{") || strings.Contains(got, "[") {
			t.Fatalf("%v leaked JSON in human mode: %s", tc.args, got)
		}
		for _, w := range tc.want {
			if !strings.Contains(got, w) {
				t.Fatalf("%v output missing %q: %s", tc.args, w, got)
			}
		}
	}

	var jsonOut, errBuf bytes.Buffer
	if err := run(context.Background(), []string{"--json", "--no-autostart", "--project", "p1", "history", "a1"}, &jsonOut, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("history --json failed: %v", err)
	}
	var parsed []map[string]any
	if err := json.Unmarshal(jsonOut.Bytes(), &parsed); err != nil || len(parsed) != 1 {
		t.Fatalf("expected valid JSON array for history --json, got %s (err=%v)", jsonOut.String(), err)
	}
}

func TestStatusNameResolutionAndStateColumn(t *testing.T) {
	var gotStatusID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/health":
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/p1/workspace":
			_, _ = w.Write([]byte(`{"statuses":[{"id":"st-wip","name":"Work In Progress","short_name":"WIP"}],"assets":[{"id":"a1","name":"court","extension":".blend","asset_path":"court.blend","status_id":"st-wip","file_status":"modified"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/projects/p1/assets/a1/status":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotStatusID, _ = body["status_id"].(string)
			_, _ = w.Write([]byte(`{"status_id":"st-wip"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	t.Setenv("CLUSTTA_BRIDGE_URL", srv.URL)
	t.Setenv("CLUSTTA_BRIDGE_TOKEN", "test-tok")

	var out, errBuf bytes.Buffer
	if err := run(context.Background(), []string{"--no-autostart", "--project", "p1", "status"}, &out, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("status failed: %v", err)
	}
	got := out.String()
	for _, want := range []string{"NAME", "STATUS", "STATE", "court.blend", "WIP", "modified"} {
		if !strings.Contains(got, want) {
			t.Fatalf("status output missing %q: %s", want, got)
		}
	}

	out.Reset()
	errBuf.Reset()
	if err := run(context.Background(), []string{"--no-autostart", "--project", "p1", "status", "a1", "--set", "wip"}, &out, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("status --set wip failed: %v", err)
	}
	if gotStatusID != "st-wip" {
		t.Fatalf("sent status_id = %q, want st-wip", gotStatusID)
	}
	if !strings.Contains(out.String(), "Updated status to WIP") {
		t.Fatalf("unexpected status update output: %s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if err := run(context.Background(), []string{"--no-autostart", "--project", "p1", "status", "a1", "--set", "unknown"}, &out, &errBuf, strings.NewReader("")); err == nil {
		t.Fatal("expected error for unknown status name")
	}
}
