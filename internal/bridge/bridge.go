package bridge

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"clustta/internal/bridge/handlers"
)

const (
	bridgePort     = "1173"
	DefaultAddress = "127.0.0.1:" + bridgePort
)

// BridgeTokenPath returns the OS-specific path for the bridge bearer token file.
func BridgeTokenPath() (string, error) {
	return getBridgeTokenPath()
}

var (
	server      *http.Server
	bridgeToken string
	serverMu    sync.Mutex
	mcpHandler  http.Handler
)

// SetMCPHandler installs an HTTP handler mounted at /mcp behind Bridge auth.
func SetMCPHandler(handler http.Handler) {
	serverMu.Lock()
	defer serverMu.Unlock()
	mcpHandler = handler
}

// NewHandler constructs the authenticated Bridge HTTP handler for tests or embedding.
func NewHandler(token string) http.Handler {
	mux := newMux()
	serverMu.Lock()
	mountedMCP := mcpHandler
	serverMu.Unlock()
	if mountedMCP != nil {
		mux.Handle("/mcp", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
			mountedMCP.ServeHTTP(w, r)
		}))
	}
	return corsMiddleware(mux, token)
}

// Start launches the bridge HTTP server in the background (non-blocking).
// Safe to call multiple times; does nothing if the server is already running.
func Start() {
	serverMu.Lock()
	defer serverMu.Unlock()

	if server != nil {
		if err := writeBridgeToken(bridgeToken); err != nil {
			log.Printf("Failed to restore bridge token: %v", err)
		}
		return
	}

	address := DefaultAddress
	listener, err := net.Listen("tcp", address)
	if err != nil {
		log.Printf("Failed to start Clustta Bridge on %s: %v", address, err)
		return
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		listener.Close()
		log.Printf("Failed to generate bridge token: %v", err)
		return
	}
	bridgeToken = hex.EncodeToString(tokenBytes)

	if err := writeBridgeToken(bridgeToken); err != nil {
		listener.Close()
		bridgeToken = ""
		log.Printf("Failed to write bridge token: %v", err)
		return
	}

	mux := newMux()
	if mcpHandler != nil {
		mountedMCP := mcpHandler
		mux.Handle("/mcp", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
			mountedMCP.ServeHTTP(w, r)
		}))
	}
	handler := corsMiddleware(mux, bridgeToken)

	server = &http.Server{
		Addr:         address,
		Handler:      handler,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	activeServer := server

	go func() {
		log.Printf("Clustta Bridge listening on %s", address)
		if err := activeServer.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Printf("Bridge server error: %v", err)
		}
	}()
	go handlers.WarmDCCCache()
}

func newMux() *http.ServeMux {
	mux := http.NewServeMux()

	// Health
	mux.HandleFunc("GET /health", handlers.Health)

	// Accounts
	mux.HandleFunc("GET /accounts", handlers.ListAccounts)
	mux.HandleFunc("GET /accounts/active", handlers.GetActiveAccount)
	mux.HandleFunc("POST /accounts/switch", handlers.SwitchAccount)

	// Studios
	mux.HandleFunc("GET /studios", handlers.ListStudios)
	mux.HandleFunc("GET /studios/active", handlers.GetActiveStudio)
	mux.HandleFunc("POST /studios/switch", handlers.SwitchStudio)

	// Projects
	mux.HandleFunc("GET /projects", handlers.ListProjects)
	mux.HandleFunc("GET /projects/active", handlers.GetActiveProject)
	mux.HandleFunc("POST /projects/switch", handlers.SwitchProject)

	// Assets
	mux.HandleFunc("GET /assets", handlers.ListAssets)

	// Checkpoints
	mux.HandleFunc("GET /assets/{assetId}/checkpoints", handlers.ListCheckpoints)

	// Versioned DCC API
	mux.HandleFunc("GET /v1/capabilities", handlers.V1Capabilities)
	mux.HandleFunc("GET /v1/bootstrap", handlers.V1Bootstrap)
	mux.HandleFunc("GET /v1/context", handlers.V1ResolveContext)
	mux.HandleFunc("GET /v1/studios", handlers.V1ListStudios)
	mux.HandleFunc("GET /v1/dccs", handlers.V1ListDCCs)
	mux.HandleFunc("POST /v1/projects", handlers.V1CreateProjectFromBody)
	mux.HandleFunc("POST /v1/studios/{studioId}/projects", handlers.V1CreateProject)
	mux.HandleFunc("GET /v1/projects", handlers.V1ListProjects)
	mux.HandleFunc("GET /v1/commands", handlers.V1ListCommands)
	mux.HandleFunc("POST /v1/projects/{projectId}/commands/{name}/run", handlers.V1RunCommand)
	mux.HandleFunc("POST /v1/projects/{projectId}/commands/{name}/plan", handlers.V1PlanCommand)
	mux.HandleFunc("POST /v1/projects/{projectId}/commands/execute", handlers.V1ExecuteCommand)
	mux.HandleFunc("GET /v1/projects/{projectId}/workspace", handlers.V1ProjectWorkspace)
	mux.HandleFunc("GET /v1/projects/{projectId}/assets", handlers.V1ListAssignedAssets)
	mux.HandleFunc("POST /v1/projects/{projectId}/assets", handlers.V1TrackAsset)
	mux.HandleFunc("POST /v1/projects/{projectId}/checkpoint-groups/preview", handlers.V1PreviewCheckpointGroup)
	mux.HandleFunc("POST /v1/projects/{projectId}/checkpoint-groups", handlers.V1CreateCheckpointGroup)
	mux.HandleFunc("GET /v1/projects/{projectId}/statuses", handlers.V1ListStatuses)
	mux.HandleFunc("POST /v1/projects/{projectId}/integrations/ayon/workfiles/resolve", handlers.V1ResolveAYONWorkfile)
	mux.HandleFunc("POST /v1/projects/{projectId}/integrations/ayon/workfiles/prepare", handlers.V1PrepareAYONWorkfile)
	mux.HandleFunc("POST /v1/projects/{projectId}/integrations/ayon/workfiles/import", handlers.V1ImportAYONWorkfile)
	mux.HandleFunc("GET /v1/projects/{projectId}/assets/{assetId}/dependencies", handlers.V1ListDependencies)
	mux.HandleFunc("GET /v1/projects/{projectId}/dependency-types", handlers.V1ListDependencyTypes)
	mux.HandleFunc("POST /v1/projects/{projectId}/assets/{assetId}/dependencies", handlers.V1CreateDependency)
	mux.HandleFunc("POST /v1/projects/{projectId}/assets/{assetId}/dependencies/import", handlers.V1ImportDependencies)
	mux.HandleFunc("POST /v1/projects/{projectId}/assets/{assetId}/dependencies/{edgeId}/selector", handlers.V1UpdateDependencySelector)
	mux.HandleFunc("GET /v1/projects/{projectId}/assets/{assetId}/dependency-options/{dependencyId}", handlers.V1DependencySelectorOptions)
	mux.HandleFunc("GET /v1/projects/{projectId}/assets/{assetId}/checkpoint-tags", handlers.V1ListCheckpointTags)
	mux.HandleFunc("POST /v1/projects/{projectId}/checkpoints/{checkpointId}/tags", handlers.V1SetCheckpointTag)
	mux.HandleFunc("POST /v1/projects/{projectId}/checkpoints/{checkpointId}/tags/{tagId}", handlers.V1SetCheckpointTag)
	mux.HandleFunc("POST /v1/projects/{projectId}/checkpoint-groups/{groupId}/tags", handlers.V1SetCheckpointTagsForGroup)
	mux.HandleFunc("DELETE /v1/projects/{projectId}/checkpoint-tags/{tagId}", handlers.V1DeleteCheckpointTag)
	mux.HandleFunc("GET /v1/projects/{projectId}/assets/{assetId}/checkpoints", handlers.V1ListCheckpoints)
	mux.HandleFunc("POST /v1/projects/{projectId}/assets/{assetId}/checkpoints", handlers.V1CreateCheckpoint)
	mux.HandleFunc("POST /v1/projects/{projectId}/assets/{assetId}/status", handlers.V1ChangeStatus)
	mux.HandleFunc("POST /v1/projects/{projectId}/assets/{assetId}/open", handlers.V1OpenAsset)
	mux.HandleFunc("POST /v1/projects/{projectId}/assets/{assetId}/reveal", handlers.V1RevealAsset)
	mux.HandleFunc("GET /v1/projects/{projectId}/assets/{assetId}/build-plan", handlers.V1DependencyBuildPlan)
	mux.HandleFunc("POST /v1/projects/{projectId}/assets/{assetId}/build-plan", handlers.V1StartDependencyBuildPlan)
	mux.HandleFunc("POST /v1/projects/{projectId}/assets/{assetId}/build", handlers.V1BuildAsset)
	mux.HandleFunc("POST /v1/projects/{projectId}/assets/{assetId}/sync", handlers.V1SyncAsset)
	mux.HandleFunc("POST /v1/projects/{projectId}/assets/{assetId}/get-latest", handlers.V1GetLatestAsset)
	mux.HandleFunc("POST /v1/projects/{projectId}/assets/{assetId}/revert", handlers.V1RevertAsset)
	mux.HandleFunc("GET /v1/jobs/{jobId}", handlers.V1GetJob)
	mux.HandleFunc("POST /v1/jobs/{jobId}/cancel", handlers.V1CancelJob)
	return mux
}

// Stop gracefully shuts down the bridge server.
func Stop() {
	serverMu.Lock()
	defer serverMu.Unlock()

	if server == nil {
		return
	}
	activeServer := server
	activeToken := bridgeToken
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := activeServer.Shutdown(ctx); err != nil {
		log.Printf("Bridge shutdown error: %v", err)
		if closeErr := activeServer.Close(); closeErr != nil {
			log.Printf("Bridge close error: %v", closeErr)
		}
	}
	server = nil

	if err := removeBridgeToken(activeToken); err != nil {
		log.Printf("Failed to remove bridge token: %v", err)
	}
	bridgeToken = ""
	handlers.ResetDCCCache()

	log.Println("Clustta Bridge stopped.")
}

func writeBridgeToken(token string) error {
	tokenPath, err := getBridgeTokenPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(tokenPath), 0700); err != nil {
		return err
	}
	return os.WriteFile(tokenPath, []byte(token), 0600)
}

func removeBridgeToken(token string) error {
	tokenPath, err := getBridgeTokenPath()
	if err != nil {
		return err
	}
	storedToken, err := os.ReadFile(tokenPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if string(storedToken) != token {
		return nil
	}
	return os.Remove(tokenPath)
}

// getBridgeTokenPath returns the path for the bridge auth token file.
func getBridgeTokenPath() (string, error) {
	var base string
	switch runtime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, "Library", "Application Support")
	default:
		appData := os.Getenv("APPDATA")
		if appData == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			appData = filepath.Join(home, ".config")
		}
		base = appData
	}
	return filepath.Join(base, "Clustta", ".bridge-token"), nil
}

// corsMiddleware validates the bridge auth token and sets CORS headers.
func corsMiddleware(next http.Handler, expectedToken string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set(
			"Access-Control-Allow-Headers",
			"Content-Type, Authorization, Idempotency-Key, X-Clustta-Studio, Mcp-Session-Id",
		)

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		// Validate auth token (skip for health check)
		if r.URL.Path != "/health" {
			auth := r.Header.Get("Authorization")
			token := strings.TrimPrefix(auth, "Bearer ")
			if token == "" || token != expectedToken {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}
