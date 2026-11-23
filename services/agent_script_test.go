package services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestScriptChangeHistory(t *testing.T) {
	content := `{"success":true,"data":{"changes":[{"path":"check.py","original":"before","modified":"after"}]}}`
	var changes []map[string]interface{}
	if err := json.Unmarshal([]byte(scriptChangeHistory(content)), &changes); err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0]["path"] != "check.py" {
		t.Fatalf("unexpected changes: %v", changes)
	}
	for _, invalid := range []string{`invalid`, `{"success":false,"data":{"changes":[{}]}}`, `{"success":true}`} {
		if scriptChangeHistory(invalid) != "" {
			t.Fatal("invalid or unsuccessful results must not display file changes")
		}
	}
}

func TestValidateAgentScriptEditRejectsExternalChanges(t *testing.T) {
	projectPath, root := prepareCodeFileProject(t)
	path := filepath.Join(root, "check.py")
	if err := os.WriteFile(path, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	document, err := (&FSService{}).ReadCodeFile(projectPath, path)
	if err != nil {
		t.Fatal(err)
	}
	args := map[string]interface{}{"path": path, "expected_identity": document.ContentIdentity, "content": "updated"}
	if err := validateAgentScriptEdit(projectPath, args); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("external edit"), 0o644); err != nil {
		t.Fatal(err)
	}
	if validateAgentScriptEdit(projectPath, args) == nil {
		t.Fatal("expected external edit to be rejected")
	}
}
