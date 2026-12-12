package release

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestReleaseWorkflowYAML(t *testing.T) {
	workflowPaths, err := filepath.Glob("../../.github/workflows/release*.yml")
	if err != nil {
		t.Fatalf("list release workflows: %v", err)
	}
	if len(workflowPaths) == 0 {
		t.Fatal("no release workflows found")
	}
	for _, workflowPath := range workflowPaths {
		input, err := os.ReadFile(workflowPath)
		if err != nil {
			t.Fatalf("read %s: %v", workflowPath, err)
		}
		var document yaml.Node
		if err := yaml.Unmarshal(input, &document); err != nil {
			t.Fatalf("parse %s: %v", workflowPath, err)
		}
	}
}
