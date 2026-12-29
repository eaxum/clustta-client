package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"clustta/internal/repository"
)

func TestValidateTrackAssetPathResolvesRelativeToWorkingDir(t *testing.T) {
	workingDir := t.TempDir()
	assetPath := filepath.Join(workingDir, "models", "court.blend")
	if err := os.MkdirAll(filepath.Dir(assetPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(assetPath, []byte("blend-data"), 0644); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	resolved, ok := validateTrackAssetPath(rec, workingDir, "models/court.blend")
	if !ok {
		t.Fatalf("expected relative path inside working dir to succeed, got %d %s", rec.Code, rec.Body.String())
	}
	if !samePath(resolved, assetPath) {
		t.Fatalf("resolved = %q, want %q", resolved, assetPath)
	}

	recEscape := httptest.NewRecorder()
	if _, ok := validateTrackAssetPath(recEscape, workingDir, "../outside.blend"); ok {
		t.Fatal("expected escaping relative path to be rejected")
	}
}

func TestV1ListCommandsAndCapabilities(t *testing.T) {
	rec := httptest.NewRecorder()
	V1ListCommands(rec, httptest.NewRequest(http.MethodGet, "/v1/commands", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("V1ListCommands status = %d, want 200", rec.Code)
	}
	var defs []commandDefinitionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &defs); err != nil {
		t.Fatalf("unmarshal commands: %v", err)
	}
	if len(defs) == 0 {
		t.Fatal("expected registered commands")
	}
	for _, d := range defs {
		if d.Name == "apply_active_script_edit" || d.Name == "reveal_in_browser" {
			t.Fatalf("desktop-only tool leaked into /v1/commands: %s", d.Name)
		}
		if d.Mode != "direct" && d.Mode != "planned" {
			t.Fatalf("command %s has unexpected mode %q", d.Name, d.Mode)
		}
	}

	capRec := httptest.NewRecorder()
	V1Capabilities(capRec, httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil))
	var caps capabilitiesResponse
	if err := json.Unmarshal(capRec.Body.Bytes(), &caps); err != nil {
		t.Fatal(err)
	}
	wantOps := map[string]bool{"studios.list": false, "dccs.list": false, "commands": false, "mcp": false}
	for _, op := range caps.Operations {
		if _, ok := wantOps[op]; ok {
			wantOps[op] = true
		}
	}
	for op, found := range wantOps {
		if !found {
			t.Fatalf("missing capability %q in %v", op, caps.Operations)
		}
	}
}

func TestV1ListDCCsReturnsJSONArray(t *testing.T) {
	rec := httptest.NewRecorder()
	V1ListDCCs(rec, httptest.NewRequest(http.MethodGet, "/v1/dccs", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("V1ListDCCs status = %d, want 200", rec.Code)
	}
	var items []dccExecutableResponse
	if err := json.Unmarshal(bytes.TrimSpace(rec.Body.Bytes()), &items); err != nil {
		t.Fatalf("unmarshal dccs: %v", err)
	}
}

func TestFindLocalDotClusttaDB(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(root, ".clustta", "hoops.clst")
	nested := filepath.Join(root, "assets", "models")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbPath, []byte("sqlite"), 0644); err != nil {
		t.Fatal(err)
	}

	gotRoot, gotDB, ok := findLocalDotClusttaDB(nested)
	if !ok || !samePath(gotRoot, root) || !samePath(gotDB, dbPath) {
		t.Fatalf("findLocalDotClusttaDB got (%q, %q, %v), want (%q, %q, true)", gotRoot, gotDB, ok, root, dbPath)
	}
}

func TestMatchesProjectRef(t *testing.T) {
	info := repository.ProjectInfo{Id: "uuid-1", Name: "My Cool Game"}
	for _, ref := range []string{"uuid-1", "My Cool Game", "my cool game", "my-cool-game"} {
		if !matchesProjectRef(info, ref) {
			t.Fatalf("expected matchesProjectRef to match %q", ref)
		}
	}
	if matchesProjectRef(info, "other-game") {
		t.Fatal("expected other-game not to match")
	}
}
