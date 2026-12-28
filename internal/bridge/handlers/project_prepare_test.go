package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"clustta/internal/auth_service"
	projectindex "clustta/internal/project_index"
	"clustta/internal/settings"
	"github.com/zalando/go-keyring"
)

func TestPrepareProjectJob(t *testing.T) {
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
	if err := auth_service.AddAccountToken(auth_service.NewOfflineAccountToken()); err != nil {
		t.Fatal(err)
	}
	if err := settings.SetProjectDirectory(filepath.Join(root, "databases")); err != nil {
		t.Fatal(err)
	}
	loc, err := settings.AddProjectLocation("Test workspace", filepath.Join(root, "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	body := `{"name":"Arena","location_id":"` + loc.ID + `"}`
	submit := func(key, payload string) jobResponse {
		t.Helper()
		req := httptest.NewRequest("POST", "/v1/studios/personal/projects", strings.NewReader(payload))
		req.SetPathValue("studioId", "personal")
		req.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		V1CreateProject(w, req)
		if w.Code != 202 {
			t.Fatalf("status %d: %s", w.Code, w.Body)
		}
		var job jobResponse
		if err := json.Unmarshal(w.Body.Bytes(), &job); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			job, err = getJob(job.ID)
			if err != nil {
				t.Fatal(err)
			}
			if job.Status == jobSucceeded || job.Status == jobFailed {
				return job
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("job timed out")
		return job
	}
	key := "arena-" + t.Name()
	first := submit(key, body)
	if first.Status != jobSucceeded {
		t.Fatal(first.Error)
	}
	result := first.Result.(map[string]string)
	if result["project_id"] == "" {
		t.Fatal("missing project ID")
	}
	if _, err := os.Stat(result["working_directory"]); err != nil {
		t.Fatal(err)
	}
	replay := submit(key, body)
	if replay.ID != first.ID {
		t.Fatal("duplicate job")
	}
	jobsMu.Lock()
	delete(idempotentJobs, strings.Join([]string{auth_service.OfflineUserID, "personal", "projects.create", key}, ":"))
	jobsMu.Unlock()
	recovered := submit(key, body)
	if recovered.Status != jobSucceeded || recovered.Result.(map[string]string)["project_id"] != result["project_id"] {
		t.Fatalf("recovery: %+v", recovered)
	}
	if collision := submit(key+"-new", body); collision.Status != jobFailed {
		t.Fatal("expected name collision")
	}
	if traversal := submit(key+"-invalid", `{"name":"../unsafe"}`); traversal.Status != jobFailed {
		t.Fatal("expected unsafe name rejection")
	}
}
