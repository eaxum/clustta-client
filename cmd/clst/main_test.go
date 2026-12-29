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
			gotStatusID, _ = body["statusId"].(string)
			_, _ = w.Write([]byte(`{"id":"job-status","status":"completed","result":{"status_id":"st-wip"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/jobs/job-status":
			_, _ = w.Write([]byte(`{"id":"job-status","status":"completed","result":{"status_id":"st-wip"}}`))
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

func TestBuildPlanTagsAndRevertContracts(t *testing.T) {
	var gotFingerprint, gotRevertCP, gotTagName, deletedTag string
	var gotAllowModified bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/health":
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/p1/assets/a1/build-plan":
			_, _ = w.Write([]byte(`{"plan_fingerprint":"fp-12345678","items":[{"asset_name":"ball.blend","action":"fetch","file_status":"missing","asset_path":"props/ball.blend"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/projects/p1/assets/a1/build":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotFingerprint, _ = body["plan_fingerprint"].(string)
			gotAllowModified, _ = body["allow_modified"].(bool)
			_, _ = w.Write([]byte(`{"id":"job-build","status":"completed","result":{"fetched":1}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/jobs/job-build":
			_, _ = w.Write([]byte(`{"id":"job-build","status":"completed","result":{"fetched":1}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/projects/p1/assets/a1/revert":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotRevertCP, _ = body["checkpointId"].(string)
			_, _ = w.Write([]byte(`{"id":"job-revert","status":"completed","result":{}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/jobs/job-revert":
			_, _ = w.Write([]byte(`{"id":"job-revert","status":"completed","result":{}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/p1/assets/a1/checkpoint-tags":
			_, _ = w.Write([]byte(`[{"id":"tag-12345678","name":"approved","checkpoint_id":"cp-12345678"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/projects/p1/checkpoints/cp-1/tags":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotTagName, _ = body["name"].(string)
			_, _ = w.Write([]byte(`{"id":"tag-new","name":"approved","checkpoint_id":"cp-1"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/projects/p1/checkpoint-tags/tag-9":
			deletedTag = "tag-9"
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	t.Setenv("CLUSTTA_BRIDGE_URL", srv.URL)
	t.Setenv("CLUSTTA_BRIDGE_TOKEN", "test-tok")

	var out, errBuf bytes.Buffer
	if err := run(context.Background(), []string{"--no-autostart", "--project", "p1", "build", "a1", "--dry-run"}, &out, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("build --dry-run failed: %v", err)
	}
	if !strings.Contains(out.String(), "ball.blend") || !strings.Contains(out.String(), "fp-12345") {
		t.Fatalf("unexpected build plan output: %s", out.String())
	}
	if gotFingerprint != "" {
		t.Fatal("build --dry-run should not POST /build")
	}

	out.Reset()
	if err := run(context.Background(), []string{"--no-autostart", "--project", "p1", "build", "a1", "--allow-modified"}, &out, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	if gotFingerprint != "fp-12345678" || !gotAllowModified {
		t.Fatalf("unexpected build body: fp=%q allow=%v", gotFingerprint, gotAllowModified)
	}

	out.Reset()
	if err := run(context.Background(), []string{"--no-autostart", "--project", "p1", "revert", "a1", "--to", "cp-99"}, &out, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("revert failed: %v", err)
	}
	if gotRevertCP != "cp-99" {
		t.Fatalf("revert sent checkpointId=%q, want cp-99", gotRevertCP)
	}

	out.Reset()
	if err := run(context.Background(), []string{"--no-autostart", "--project", "p1", "tags", "list", "a1"}, &out, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("tags list failed: %v", err)
	}
	if !strings.Contains(out.String(), "TAG") || !strings.Contains(out.String(), "approved") {
		t.Fatalf("unexpected tags list output: %s", out.String())
	}

	out.Reset()
	if err := run(context.Background(), []string{"--no-autostart", "--project", "p1", "tags", "set", "cp-1", "--name", "approved"}, &out, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("tags set failed: %v", err)
	}
	if gotTagName != "approved" {
		t.Fatalf("tags set sent name=%q, want approved", gotTagName)
	}

	out.Reset()
	if err := run(context.Background(), []string{"--no-autostart", "--project", "p1", "tags", "delete", "tag-9"}, &out, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("tags delete failed: %v", err)
	}
	if deletedTag != "tag-9" {
		t.Fatalf("expected tag-9 to be deleted, got %q", deletedTag)
	}

	// Verify singular tag and log aliases work identically.
	out.Reset()
	if err := run(context.Background(), []string{"--no-autostart", "--project", "p1", "tag", "list", "a1"}, &out, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("tag list alias failed: %v", err)
	}
	if !strings.Contains(out.String(), "approved") {
		t.Fatalf("unexpected tag list output: %s", out.String())
	}
}

func TestParseCloneTargetAndHelpOutput(t *testing.T) {
	studio, project, studioURL, err := parseCloneTarget("https://studio.example.com/hoops")
	if err != nil || studio != "studio.example.com" || project != "hoops" || studioURL != "https://studio.example.com" {
		t.Fatalf("self-hosted URL parsed as (%q, %q, %q, %v)", studio, project, studioURL, err)
	}

	studio, project, studioURL, err = parseCloneTarget("https://app.clustta.com/studio/s-1/hoops")
	if err != nil || studio != "s-1" || project != "hoops" || studioURL != "https://app.clustta.com/studio/s-1" {
		t.Fatalf("cloud URL parsed as (%q, %q, %q, %v)", studio, project, studioURL, err)
	}

	studio, project, _, err = parseCloneTarget("eaxum-creative/hoops")
	if err != nil || studio == "" || project != "hoops" {
		t.Fatalf("shorthand parsed as (%q, %q, %v)", studio, project, err)
	}

	if _, _, _, err := parseCloneTarget("not-a-valid-target"); err == nil {
		t.Fatal("expected error for invalid clone target")
	}

	var shortHelp, verboseHelp, errBuf bytes.Buffer
	if err := run(context.Background(), []string{"--help"}, &shortHelp, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("--help failed: %v", err)
	}
	for _, header := range []string{"GETTING STARTED & AUTH", "MANIFEST SYNC & VERIFICATION", "ASSET WORKFLOWS", "BRIDGE & AI INTEGRATIONS"} {
		if !strings.Contains(shortHelp.String(), header) {
			t.Fatalf("short help missing header %q", header)
		}
	}
	if strings.Contains(shortHelp.String(), "Details:") {
		t.Fatal("short help should not include verbose Details lines")
	}

	if err := run(context.Background(), []string{"--help", "--verbose"}, &verboseHelp, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("--help --verbose failed: %v", err)
	}
	if !strings.Contains(verboseHelp.String(), "Usage:") || !strings.Contains(verboseHelp.String(), "Details:") {
		t.Fatal("verbose help should include Usage and Details sections")
	}
}

func TestProgressReporterModes(t *testing.T) {
	var buf bytes.Buffer
	pr := newProgressReporter(&buf, false)
	pr.tty = true
	pr.Update("Downloading", 50)
	if !strings.Contains(buf.String(), "[==========>         ]  50% Downloading") {
		t.Fatalf("unexpected TTY progress output: %q", buf.String())
	}
	pr.Finish()
	if !strings.HasSuffix(buf.String(), "\r") {
		t.Fatalf("expected Finish() to clear TTY line, got: %q", buf.String())
	}

	buf.Reset()
	nonTTY := newProgressReporter(&buf, false)
	nonTTY.tty = false
	nonTTY.Start("Loading...")
	if buf.Len() != 0 {
		t.Fatalf("expected non-TTY Start() to stay silent, got: %q", buf.String())
	}
	nonTTY.Update("Working", 40)
	nonTTY.Update("Working", 40)
	if strings.Count(buf.String(), "\n") != 1 {
		t.Fatalf("expected duplicate non-TTY update to be skipped, got: %q", buf.String())
	}

	buf.Reset()
	silent := newProgressReporter(&buf, true)
	silent.Update("Hidden", 50)
	if buf.Len() != 0 {
		t.Fatalf("expected silent progress reporter to write nothing, got: %q", buf.String())
	}

	buf.Reset()
	spin := newProgressReporter(&buf, false)
	spin.tty = true
	spin.Start("Cloning hoops...")
	if !strings.Contains(buf.String(), "Cloning hoops...") {
		t.Fatalf("expected Start() to render indeterminate spinner stage, got: %q", buf.String())
	}
	spin.Update("Receiving 20 MB/40 MB | Data saved: 20 MB (50.00%)", 50)
	if !strings.Contains(buf.String(), ansiBlue) || !strings.Contains(buf.String(), ansiGreen) {
		t.Fatalf("expected split blue/green ANSI progress bar, got: %q", buf.String())
	}
	spin.Finish()
}

func TestStatusMineFlagAndInitShorthand(t *testing.T) {
	var seenQueries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/health" {
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		if r.URL.Path == "/v1/projects/p1/workspace" {
			seenQueries = append(seenQueries, r.URL.RawQuery)
			_, _ = w.Write([]byte(`{"statuses":[],"assets":[]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	t.Setenv("CLUSTTA_BRIDGE_URL", srv.URL)
	t.Setenv("CLUSTTA_BRIDGE_TOKEN", "test-tok")

	var out, errBuf bytes.Buffer
	if err := run(context.Background(), []string{"--no-autostart", "--project", "p1", "status"}, &out, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("status failed: %v", err)
	}
	if err := run(context.Background(), []string{"--no-autostart", "--project", "p1", "status", "--mine"}, &out, &errBuf, strings.NewReader("")); err != nil {
		t.Fatalf("status --mine failed: %v", err)
	}
	if len(seenQueries) != 2 || seenQueries[0] != "assigned=false" || seenQueries[1] != "" {
		t.Fatalf("unexpected workspace queries: %#v", seenQueries)
	}

	if got := parseSavedPercent("Receiving 10 MB/40 MB | Data saved: 30 MB (75.00%)"); got != 75.0 {
		t.Fatalf("parseSavedPercent = %v, want 75.0", got)
	}
}
