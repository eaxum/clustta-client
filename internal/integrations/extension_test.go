package integrations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"clustta/internal/extensions"
)

type recordingInvoker struct {
	request extensions.HostRequest
}

func (r *recordingInvoker) Invoke(request extensions.HostRequest, _ extensions.ProgressFunc) (json.RawMessage, error) {
	r.request = request
	return nil, nil
}

func uploadPreviewParams(t *testing.T, checkpointVersion int64) map[string]any {
	t.Helper()
	filePath := filepath.Join(t.TempDir(), "preview.png")
	if err := os.WriteFile(filePath, []byte("preview"), 0o600); err != nil {
		t.Fatal(err)
	}
	invoker := &recordingInvoker{}
	client := newExtensionClient(t.TempDir(), extensions.Manifest{ID: "test.extension"}, invoker)
	if err := client.UploadPreview("token", "https://example.test", "project", "asset", "checkpoint", checkpointVersion, filePath, "comment", "status", nil); err != nil {
		t.Fatal(err)
	}
	if invoker.request.Method != "uploadPreview" {
		t.Fatalf("unexpected method %q", invoker.request.Method)
	}
	params := map[string]any{}
	if err := json.Unmarshal(invoker.request.Params, &params); err != nil {
		t.Fatal(err)
	}
	return params
}

func TestUploadPreviewIncludesCheckpointVersion(t *testing.T) {
	params := uploadPreviewParams(t, 7)
	if params["checkpointVersion"] != float64(7) {
		t.Fatalf("expected checkpointVersion 7, got %#v", params["checkpointVersion"])
	}
	if params["checkpointId"] != "checkpoint" || params["taskStatusId"] != "status" {
		t.Fatalf("existing params changed: %#v", params)
	}
}

func TestUploadPreviewOmitsCheckpointVersionWhenUnknown(t *testing.T) {
	for _, version := range []int64{0, -1} {
		params := uploadPreviewParams(t, version)
		if _, present := params["checkpointVersion"]; present {
			t.Fatalf("expected checkpointVersion to be omitted for %d, got %#v", version, params)
		}
	}
}
