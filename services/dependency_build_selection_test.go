package services

import (
	"testing"

	"clustta/internal/repository/models"
)

func TestSelectDependencyBuildEntriesPreservesPlanOrder(t *testing.T) {
	plan := models.DependencyBuildPlan{
		Entries: []models.DependencyBuildPlanEntry{
			{AssetId: "transitive"},
			{AssetId: "direct"},
			{AssetId: "root"},
		},
	}

	selected, err := selectDependencyBuildEntries(plan, []string{"root", "transitive"})
	if err != nil {
		t.Fatal(err)
	}
	if len(selected.Entries) != 2 || selected.Entries[0].AssetId != "transitive" || selected.Entries[1].AssetId != "root" {
		t.Fatalf("expected selected entries in dependency-first order, got %+v", selected.Entries)
	}
}

func TestSelectDependencyBuildEntriesRejectsInvalidSelection(t *testing.T) {
	plan := models.DependencyBuildPlan{
		Entries: []models.DependencyBuildPlanEntry{{AssetId: "root"}},
	}

	if _, err := selectDependencyBuildEntries(plan, []string{}); err == nil {
		t.Fatal("expected an empty selection error")
	}
	if _, err := selectDependencyBuildEntries(plan, []string{"unknown"}); err == nil {
		t.Fatal("expected an unknown asset error")
	}
}
