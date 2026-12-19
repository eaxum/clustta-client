package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"clustta/internal/auth_service"
	"clustta/internal/project_index"
	"clustta/internal/repository"
	"clustta/services"

	"github.com/jmoiron/sqlx"
	"github.com/zalando/go-keyring"
)

func waitGroupJob(t *testing.T, id string) jobResponse {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		job, err := getJob(id)
		if err != nil {
			t.Fatal(err)
		}
		if job.Status == jobSucceeded || job.Status == jobFailed || job.Status == jobCancelled {
			return job
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("job timed out")
	return jobResponse{}
}

func TestCheckpointGroupHTTPWorkflow(t *testing.T) {
	keyring.MockInit()
	auth_service.ResetAccountCache()
	t.Cleanup(func() {
		auth_service.ResetAccountCache()
		keyring.MockInit()
	})
	if err := auth_service.AddAccountToken(auth_service.NewOfflineAccountToken()); err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	configDirectory := filepath.Join(directory, "config")
	t.Setenv("APPDATA", configDirectory)
	t.Setenv("XDG_CONFIG_HOME", configDirectory)
	t.Setenv("HOME", configDirectory)
	t.Cleanup(projectindex.Reset)
	projectPath := filepath.Join(directory, "test.clst")
	root := filepath.Join(directory, "workspace")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sqlx.Open("sqlite3", projectPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(repository.ProjectSchema); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`
		INSERT INTO role (id, mtime, name, create_collection, create_asset, create_checkpoint, project_wide_scope, synced)
		VALUES ('role', 1, 'admin', 1, 1, 1, 1, 1);
		INSERT INTO user (id, mtime, added_at, first_name, last_name, username, email, role_id, synced)
		VALUES ('offline-user', 1, 1, 'Offline', 'User', 'offline', 'offline@local', 'role', 1);
		INSERT INTO collection_type (id, mtime, name, icon, synced) VALUES ('collection', 1, 'generic', 'folder', 1);
		INSERT INTO asset_type (id, mtime, name, icon, synced) VALUES ('asset', 1, 'generic', 'file', 1);
		INSERT INTO status (id, mtime, name, short_name, color, synced) VALUES ('todo', 1, 'todo', 'todo', '#ffffff', 1);
		INSERT INTO config (name, value, mtime, synced) VALUES ('project_id', 'group-project', 1, 1);
		INSERT INTO config (name, value, mtime, synced) VALUES ('working_dir', ?, 1, 1);
	`, root); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "test.uasset"), []byte("unreal test content"), 0o600); err != nil {
		t.Fatal(err)
	}
	refresh, previous, err := projectindex.BeginStudioRefresh(auth_service.OfflineUserID, "", "Personal")
	if err != nil {
		t.Fatal(err)
	}
	canonical, fingerprint, err := projectindex.LocalFingerprint(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = projectindex.FinishStudioRefresh(refresh, projectindex.StudioRefreshResult{
		RemoteSuccess: true, LocalSuccess: true, LocalRoot: directory, PreviousLocal: previous,
		Local: []projectindex.LocalListing{{DatabasePath: canonical, Fingerprint: fingerprint, Project: repository.ProjectInfo{
			Id: "group-project", Name: "Test", Uri: projectPath, WorkingDirectory: root, IsDownloaded: true, IsTracked: true,
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(handler http.HandlerFunc, body []byte, key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/projects/group-project/checkpoint-groups", bytes.NewReader(body))
		r.SetPathValue("projectId", "group-project")
		r.Header.Set("X-Clustta-Studio", "Personal")
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		handler(w, r)
		return w
	}
	w := call(V1PreviewCheckpointGroup, []byte(`{"entries":[{"path":"test.uasset"}]}`), "")
	if w.Code != http.StatusAccepted {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	var queued jobResponse
	if err = json.Unmarshal(w.Body.Bytes(), &queued); err != nil {
		t.Fatal(err)
	}
	preview := waitGroupJob(t, queued.ID)
	if preview.Status != jobSucceeded {
		t.Fatalf("preview failed: %+v", preview)
	}
	body, err := json.Marshal(preview.Result)
	if err != nil {
		t.Fatal(err)
	}
	if response := call(V1CreateCheckpointGroup, body, ""); response.Code != http.StatusBadRequest {
		t.Fatal("missing idempotency key accepted")
	}
	var firstGroup string
	for attempt := 0; attempt < 2; attempt++ {
		w = call(V1CreateCheckpointGroup, body, "stable-request")
		if w.Code != http.StatusAccepted {
			t.Fatalf("submit: %d %s", w.Code, w.Body.String())
		}
		if err = json.Unmarshal(w.Body.Bytes(), &queued); err != nil {
			t.Fatal(err)
		}
		job := waitGroupJob(t, queued.ID)
		if job.Status != jobSucceeded {
			t.Fatalf("submit failed: %+v", job)
		}
		result := job.Result.(services.CheckpointGroupResult)
		if attempt == 0 {
			firstGroup = result.GroupID
		} else if firstGroup != result.GroupID {
			t.Fatal("duplicate checkpoint group")
		}
	}
}

func TestCheckpointGroupCancellationDoesNotReportCommittedWorkCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	release := make(chan struct{})
	job := startJobWithCancel("checkpoint-group", "", true, cancel, func(func(string, int)) (any, error) {
		close(started)
		<-release
		return "committed", nil
	})
	<-started
	if _, err := cancelJob(job.ID); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != context.Canceled {
		t.Fatal("job-specific cancellation was not delivered")
	}
	close(release)
	if result := waitGroupJob(t, job.ID); result.Status != jobSucceeded {
		t.Fatalf("committed result lost: %+v", result)
	}
}
