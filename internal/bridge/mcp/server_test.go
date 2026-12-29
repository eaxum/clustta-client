package mcpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"clustta/internal/bridge"
	"clustta/internal/bridgeclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPServerListsCuratedToolsAndResources(t *testing.T) {
	client := bridgeclient.New(bridgeclient.Config{BaseURL: "http://127.0.0.1:1", Token: "tok"})
	srv := NewServer(client)

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ctx := context.Background()
	srvSession, err := srv.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	defer srvSession.Close()

	mcpClient := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	cliSession, err := mcpClient.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cliSession.Close()

	toolsRes, err := cliSession.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	tools := map[string]*mcp.Tool{}
	for _, tool := range toolsRes.Tools {
		tools[tool.Name] = tool
	}

	required := []string{
		"resolve_context", "list_studios", "list_projects", "get_workspace",
		"query_entities", "audit_entities", "list_checkpoints", "list_dependencies",
		"list_checkpoint_tags", "create_project", "track_file", "create_checkpoint",
		"create_checkpoint_group", "set_asset_status", "set_checkpoint_tag",
		"manage_dependencies", "sync_asset", "get_latest", "build_asset",
		"revert_asset", "list_batch_commands", "plan_batch_command",
		"execute_batch_plan", "check_manifest", "sync_manifest", "update_manifest",
	}
	for _, name := range required {
		if _, ok := tools[name]; !ok {
			t.Fatalf("missing MCP tool %q", name)
		}
	}
	for _, forbidden := range []string{"apply_active_script_edit", "apply_browser_filter", "reveal_in_browser"} {
		if _, ok := tools[forbidden]; ok {
			t.Fatalf("desktop-only tool leaked into MCP server: %q", forbidden)
		}
	}
	if !tools["list_studios"].Annotations.ReadOnlyHint {
		t.Fatal("expected list_studios to have readOnlyHint=true")
	}
	if !tools["plan_batch_command"].Annotations.ReadOnlyHint {
		t.Fatal("expected plan_batch_command to have readOnlyHint=true")
	}
	if tools["execute_batch_plan"].Annotations.DestructiveHint == nil || !*tools["execute_batch_plan"].Annotations.DestructiveHint {
		t.Fatal("expected execute_batch_plan to have destructiveHint=true")
	}

	resList, err := cliSession.ListResources(ctx, nil)
	if err != nil {
		t.Fatalf("list resources: %v", err)
	}
	if len(resList.Resources) == 0 || resList.Resources[0].URI != "clustta://bootstrap" {
		t.Fatalf("unexpected resources: %#v", resList.Resources)
	}
}

type bearerRoundTripper struct {
	token string
	base  http.RoundTripper
}

func (rt bearerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+rt.token)
	base := rt.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(clone)
}

func TestMCPStreamableHTTPAuthAndProgress(t *testing.T) {
	const token = "secret-mcp-token"
	var polls atomic.Int32
	mockBackend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/studios":
			_, _ = w.Write([]byte(`[{"id":"s1","name":"Eaxum Creative"}]`))
		case "/v1/projects/p1/assets/a1/sync":
			_, _ = w.Write([]byte(`{"id":"job-sync","status":"running","stage":"Uploading","progress":25}`))
		case "/v1/jobs/job-sync":
			if polls.Add(1) == 1 {
				_, _ = w.Write([]byte(`{"id":"job-sync","status":"running","stage":"Uploading","progress":60}`))
				return
			}
			_, _ = w.Write([]byte(`{"id":"job-sync","status":"completed","stage":"Done","progress":100,"result":{"synced":true}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockBackend.Close()

	bridge.SetMCPHandler(NewHTTPHandler(func(r *http.Request) *bridgeclient.Client {
		auth := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		return bridgeclient.New(bridgeclient.Config{
			BaseURL:   mockBackend.URL,
			Token:     strings.TrimSpace(auth),
			AutoStart: false,
		})
	}))
	defer bridge.SetMCPHandler(nil)

	bridgeSrv := httptest.NewServer(bridge.NewHandler(token))
	defer bridgeSrv.Close()

	// Unauthenticated POST /mcp must be rejected.
	resp, err := http.Post(bridgeSrv.URL+"/mcp", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("unauthenticated POST /mcp: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated POST /mcp status = %d, want 401", resp.StatusCode)
	}

	var mu sync.Mutex
	var progressEvents []float64
	mcpClient := mcp.NewClient(&mcp.Implementation{Name: "http-test", Version: "1.0.0"}, &mcp.ClientOptions{
		ProgressNotificationHandler: func(_ context.Context, req *mcp.ProgressNotificationClientRequest) {
			mu.Lock()
			progressEvents = append(progressEvents, req.Params.Progress)
			mu.Unlock()
		},
	})
	transport := &mcp.StreamableClientTransport{
		Endpoint:   bridgeSrv.URL + "/mcp",
		HTTPClient: &http.Client{Transport: bearerRoundTripper{token: token}},
	}
	ctx := context.Background()
	session, err := mcpClient.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("StreamableClientTransport connect: %v", err)
	}
	defer session.Close()

	studiosRes, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_studios"})
	if err != nil {
		t.Fatalf("call list_studios: %v", err)
	}
	if studiosRes.IsError || len(studiosRes.Content) == 0 {
		t.Fatalf("unexpected list_studios result: %#v", studiosRes)
	}
	if text, ok := studiosRes.Content[0].(*mcp.TextContent); !ok || !strings.Contains(text.Text, "Eaxum Creative") {
		t.Fatalf("expected Eaxum Creative in list_studios response, got %#v", studiosRes.Content[0])
	}

	syncParams := &mcp.CallToolParams{
		Name:      "sync_asset",
		Arguments: map[string]any{"project_id": "p1", "asset_id": "a1"},
	}
	syncParams.SetProgressToken("tok-progress-1")
	syncRes, err := session.CallTool(ctx, syncParams)
	if err != nil {
		t.Fatalf("call sync_asset: %v", err)
	}
	if syncRes.IsError {
		t.Fatalf("sync_asset returned error: %#v", syncRes)
	}
	mu.Lock()
	gotProgress := len(progressEvents)
	mu.Unlock()
	if gotProgress == 0 {
		t.Fatal("expected at least one notifications/progress event during sync_asset")
	}
}
