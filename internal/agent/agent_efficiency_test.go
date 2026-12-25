package agent

import (
	agentcommands "clustta/internal/agent/commands"
	"clustta/internal/agent/planning"
	"clustta/internal/agent/scope"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestSerializeToolResultForLLMCompactsPlanningResult(t *testing.T) {
	items := make([]map[string]interface{}, 0, 25)
	for i := range 25 {
		status := "applied"
		var warnings []string
		if i == 23 {
			status = "skipped"
			warnings = []string{"already exists"}
		}
		item := map[string]interface{}{
			"type":   scope.TypeAsset,
			"id":     fmt.Sprintf("asset-%02d", i),
			"name":   fmt.Sprintf("shot_%02d_lighting", i),
			"status": status,
			"entity": scope.Entity{
				Type:       scope.TypeAsset,
				ID:         fmt.Sprintf("asset-%02d", i),
				Name:       fmt.Sprintf("shot_%02d_lighting", i),
				Path:       `C:\Users\artist\Projects\Show\Sequences\0010\shot_lighting.blend`,
				ParentPath: "/Sequences/0010/",
				Metadata: map[string]interface{}{
					"asset_type_icon": "lamp",
					"status":          "retake",
				},
			},
		}
		if len(warnings) > 0 {
			item["warnings"] = warnings
		}
		items = append(items, item)
	}

	raw := planning.Result{
		PlanID:       "plan-1",
		Command:      "batch_change_status",
		Applied:      24,
		Skipped:      1,
		Failed:       0,
		LocalOnly:    true,
		RequiresSync: true,
		Items:        items,
	}
	res := ToolResult{Success: true, Data: raw}
	full := SerializeToolResult(res)
	compact := SerializeToolResultForLLM("batch_change_status", res)

	if len(compact) >= len(full)/3 {
		t.Fatalf("expected compact payload much smaller than full (%d vs %d bytes)", len(compact), len(full))
	}

	var parsed struct {
		Success bool `json:"success"`
		Data    struct {
			Applied      int                      `json:"applied"`
			Skipped      int                      `json:"skipped"`
			Items        []map[string]interface{} `json:"items"`
			SampleItems  []map[string]interface{} `json:"sample_items"`
			ProblemItems []map[string]interface{} `json:"problem_items"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(compact), &parsed); err != nil {
		t.Fatalf("unmarshal compact result: %v", err)
	}
	if parsed.Data.Applied != 24 || parsed.Data.Skipped != 1 {
		t.Fatalf("unexpected counts: %+v", parsed.Data)
	}
	if len(parsed.Data.Items) != 0 {
		t.Fatalf("expected items omitted, got %d", len(parsed.Data.Items))
	}
	if len(parsed.Data.SampleItems) != maxLLMSampleItems {
		t.Fatalf("expected %d sample items, got %d", maxLLMSampleItems, len(parsed.Data.SampleItems))
	}
	if len(parsed.Data.ProblemItems) != 1 || parsed.Data.ProblemItems[0]["id"] != "asset-23" {
		t.Fatalf("unexpected problem items: %#v", parsed.Data.ProblemItems)
	}
	if _, hasEntity := parsed.Data.ProblemItems[0]["entity"]; hasEntity {
		t.Fatalf("problem item should not embed full entity")
	}
	if len(raw.Items) != 25 {
		t.Fatalf("original planning.Result was mutated")
	}
}

func TestSerializeToolResultForLLMCompactsScopeResult(t *testing.T) {
	res := ToolResult{
		Success: true,
		Data: scope.Result{
			Request: scope.Request{Source: "entity", EntityID: "seq-1", Recursive: true},
			Entities: []scope.Entity{
				{
					Type:         scope.TypeAsset,
					ID:           "a-1",
					Name:         "0010-anim",
					Path:         `C:\Projects\Show\0010\0010-anim.blend`,
					ParentID:     "shot-1",
					CollectionID: "shot-1",
					ParentPath:   "/Seq/0010/",
					Extension:    ".blend",
					Metadata: map[string]interface{}{
						"asset_type":      "Animation",
						"asset_type_icon": "man-running",
						"assignee":        "",
						"is_resource":     false,
						"tags":            []interface{}{},
					},
				},
				{
					Type:       scope.TypeUntrackedAsset,
					ID:         "u-1",
					Name:       "temp.blend",
					Path:       `C:\Projects\Show\0010\temp.blend`,
					ParentID:   "shot-1",
					ParentPath: "/Seq/0010/",
				},
			},
		},
	}

	compact := SerializeToolResultForLLM("query_entities", res)
	for _, unwanted := range []string{"asset_type_icon", `"assignee"`, `"is_resource"`, `"collection_id"`, `0010-anim.blend`} {
		if strings.Contains(compact, unwanted) {
			t.Fatalf("compact scope result should omit %s: %s", unwanted, compact)
		}
	}
	if !strings.Contains(compact, "temp.blend") {
		t.Fatalf("compact scope result should keep path for untracked entity: %s", compact)
	}
	if !strings.Contains(compact, `"count":2`) {
		t.Fatalf("compact scope result should include count: %s", compact)
	}
}

func TestSerializeToolResultForLLMPreservesScriptEditChanges(t *testing.T) {
	res := ToolResult{
		Success: true,
		Data: map[string]interface{}{
			"saved": true,
			"changes": []map[string]interface{}{
				{"path": "scripts/render.py", "summary": "update output"},
			},
		},
	}
	compact := SerializeToolResultForLLM("update_project_script", res)
	if !strings.Contains(compact, `"changes"`) || !strings.Contains(compact, "scripts/render.py") {
		t.Fatalf("script edit changes should be preserved: %s", compact)
	}
}

func TestFormatPermissionsSummaryDeterministic(t *testing.T) {
	allAllowed := map[string]bool{"view_asset": true, "update_asset": true, "delete_asset": true}
	if got := formatPermissionsSummary("alice", "admin", allAllowed); !strings.Contains(got, "permissions: all") {
		t.Fatalf("unexpected all-allowed summary: %q", got)
	}

	mostlyAllowed := map[string]bool{"view_asset": true, "update_asset": true, "delete_asset": false}
	got := formatPermissionsSummary("bob", "artist", mostlyAllowed)
	if !strings.Contains(got, "all permissions except: delete_asset") {
		t.Fatalf("unexpected mostly-allowed summary: %q", got)
	}

	mostlyDenied := map[string]bool{"view_asset": true, "update_asset": false, "delete_asset": false}
	got = formatPermissionsSummary("carol", "viewer", mostlyDenied)
	if !strings.Contains(got, "allowed permissions: view_asset") {
		t.Fatalf("unexpected mostly-denied summary: %q", got)
	}
}

func TestSystemPromptOmitsMandatoryPermissionCall(t *testing.T) {
	prompt := buildSystemPrompt("Current user: alice (role: admin, permissions: all)\n")
	if strings.Contains(prompt, "FIRST call get_my_permissions") {
		t.Fatalf("system prompt still instructs mandatory get_my_permissions call")
	}
	if !strings.Contains(prompt, `pairing.strategy="same_parent"`) {
		t.Fatalf("system prompt missing same_parent pairing guidance")
	}
}

func TestScopeSchemaRetainsKeysWithoutVerboseDescriptions(t *testing.T) {
	schema := agentcommands.ScopeSchema([]string{"asset", "collection"})
	if _, hasDesc := schema["description"]; hasDesc {
		t.Fatalf("root ScopeSchema should omit verbose description")
	}
	props, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected properties map in ScopeSchema")
	}
	for _, key := range []string{"source", "entity_id", "entity_ids", "path", "recursive", "types", "selection", "filters", "limit"} {
		if _, exists := props[key]; !exists {
			t.Fatalf("ScopeSchema missing required property %q", key)
		}
	}
}
