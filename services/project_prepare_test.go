package services

import (
	"clustta/internal/auth_service"
	projectindex "clustta/internal/project_index"
	"clustta/internal/settings"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/klauspost/compress/zstd"
	"github.com/zalando/go-keyring"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSelfHostedProjectPreparationResumesClone(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"APPDATA", "HOME", "USERPROFILE", "XDG_CONFIG_HOME"} {
		t.Setenv(key, root)
	}
	keyring.MockInit()
	auth_service.ResetAccountCache()
	settings.ResetUserSettings()
	t.Cleanup(func() {
		projectindex.Reset()
		settings.ResetUserSettings()
		auth_service.ResetAccountCache()
		keyring.MockInit()
	})
	projectID := uuid.NewString()
	studioID := uuid.NewString()
	var creates atomic.Int32
	var unavailable atomic.Bool
	unavailable.Store(true)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/studio-info":
			json.NewEncoder(w).Encode(map[string]string{"id": studioID, "name": "Studio", "url": server.URL})
		case strings.HasSuffix(r.URL.Path, "/Arena") && r.Method == "POST":
			creates.Add(1)
			json.NewEncoder(w).Encode(map[string]string{"id": projectID})
		case strings.HasSuffix(r.URL.Path, "/Arena"):
			json.NewEncoder(w).Encode(map[string]string{"id": projectID, "name": "Arena"})
		case strings.HasSuffix(r.URL.Path, "/data"):
			if unavailable.Load() {
				http.Error(w, "studio unavailable", 503)
				return
			}
			encoder, err := zstd.NewWriter(nil, zstd.WithZeroFrames(true))
			if err != nil {
				t.Error(err)
				return
			}
			defer encoder.Close()
			w.Write(encoder.EncodeAll(nil, nil))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	user := auth_service.User{Id: uuid.NewString(), Email: "test@example.com", Username: "artist"}
	if err := auth_service.AddAccountToken(auth_service.AccountToken{SessionId: "test", User: user, AuthMode: auth_service.AuthModeStudio, AuthHost: server.URL, StudioId: studioID}); err != nil {
		t.Fatal(err)
	}
	if err := settings.SetSharedProjectDirectory(filepath.Join(root, "shared")); err != nil {
		t.Fatal(err)
	}
	loc, err := settings.AddProjectLocation("Workspace", filepath.Join(root, "work"))
	if err != nil {
		t.Fatal(err)
	}
	run := func() (string, error) {
		info, err := PrepareStudioProject(context.Background(), user.Id, studioID, "create-arena", ProjectCreationOptions{Name: "Arena", LocationID: loc.ID}, false, "", func(string, int) {})
		return info.Id, err
	}
	if _, err := run(); err == nil || !strings.Contains(err.Error(), projectID) {
		t.Fatalf("expected recoverable clone error with project ID, got %v", err)
	}
	unavailable.Store(false)
	for i := 0; i < 2; i++ {
		id, err := run()
		if err != nil || id != projectID {
			t.Fatalf("retry returned %q, %v", id, err)
		}
	}
	if creates.Load() != 1 {
		t.Fatalf("created studio project %d times", creates.Load())
	}
}
