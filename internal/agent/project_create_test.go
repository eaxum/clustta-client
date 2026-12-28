package agent

import (
	"strings"
	"testing"
)

func TestStudioSessionToolFiltering(t *testing.T) {
	studioTools := buildOpenAITools(true)
	if len(studioTools) != 2 {
		t.Fatalf("expected 2 studio session tools, got %d", len(studioTools))
	}

	got := map[string]bool{}
	for _, tool := range studioTools {
		got[tool.Function.Name] = true
	}
	if !got["list_studios"] || !got["create_project"] {
		t.Fatalf("expected list_studios and create_project, got %v", got)
	}

	fullTools := buildOpenAITools(false)
	if len(fullTools) <= 2 {
		t.Fatalf("expected full tool list to have more than 2 tools, got %d", len(fullTools))
	}

	hasCreateProject := false
	for _, tool := range fullTools {
		if tool.Function.Name == "create_project" {
			hasCreateProject = true
			break
		}
	}
	if !hasCreateProject {
		t.Fatal("expected full tool list to include create_project")
	}
}

func TestCreateProjectToolRiskAndPreview(t *testing.T) {
	if got := GetToolRisk("create_project"); got != RiskDestructive {
		t.Fatalf("GetToolRisk(create_project) = %q, want %q", got, RiskDestructive)
	}
	if !IsDestructive("create_project") {
		t.Fatal("expected IsDestructive(create_project) to be true")
	}

	args := map[string]interface{}{"name": "Arena", "studio_id": "personal"}
	preview := buildToolPreview("studio-session:user-1", "create_project", args)
	if preview.Operation != previewOperationCreate {
		t.Fatalf("preview.Operation = %q, want %q", preview.Operation, previewOperationCreate)
	}
	if !strings.Contains(preview.Summary, "Arena") || !strings.Contains(preview.Summary, "personal") {
		t.Fatalf("preview.Summary = %q, expected it to contain Arena and personal", preview.Summary)
	}
}
