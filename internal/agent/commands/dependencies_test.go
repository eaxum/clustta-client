package commands

import (
	"clustta/internal/agent/planning"
	"clustta/internal/agent/scope"
	"testing"
)

func TestPairAllToEachCreatesEveryLink(t *testing.T) {
	targets := []scope.Entity{
		{Type: scope.TypeAsset, ID: "house-1"},
		{Type: scope.TypeAsset, ID: "house-2"},
	}
	dependencies := []scope.Entity{
		{Type: scope.TypeAsset, ID: "ben-1"},
		{Type: scope.TypeAsset, ID: "ben-2"},
		{Type: scope.TypeAsset, ID: "ben-3"},
	}

	pairs := pairAllToEach(targets, dependencies)

	if len(pairs) != 6 {
		t.Fatalf("pairAllToEach() created %d pairs, want 6", len(pairs))
	}
	if pairs[0].Target.ID != "house-1" || pairs[0].Dependency.ID != "ben-1" {
		t.Fatalf("first pair = %s -> %s, want house-1 -> ben-1", pairs[0].Target.ID, pairs[0].Dependency.ID)
	}
	if pairs[5].Target.ID != "house-2" || pairs[5].Dependency.ID != "ben-3" {
		t.Fatalf("last pair = %s -> %s, want house-2 -> ben-3", pairs[5].Target.ID, pairs[5].Dependency.ID)
	}
}

func TestPairSameNameSiblingsUsesNameAndParent(t *testing.T) {
	targets := []scope.Entity{
		{Type: scope.TypeAsset, ID: "hero-task", Name: "Hero", ParentID: "characters"},
		{Type: scope.TypeAsset, ID: "hero-other", Name: "Hero", ParentID: "props"},
		{Type: scope.TypeAsset, ID: "missing", Name: "Missing", ParentID: "characters"},
	}
	dependencies := []scope.Entity{
		{Type: scope.TypeCollection, ID: "hero-collection", Name: "hero", ParentID: "characters"},
		{Type: scope.TypeCollection, ID: "hero-props", Name: "Hero", ParentID: "props"},
	}

	pairs := pairSameNameSiblings(targets, dependencies)

	if pairs[0].Dependency.ID != "hero-collection" {
		t.Fatalf("first dependency = %q, want hero-collection", pairs[0].Dependency.ID)
	}
	if pairs[1].Dependency.ID != "hero-props" {
		t.Fatalf("second dependency = %q, want hero-props", pairs[1].Dependency.ID)
	}
	if pairs[2].Dependency.ID != "" || pairs[2].Warning == "" {
		t.Fatalf("missing sibling pair = %#v, want warning without dependency", pairs[2])
	}
}

func TestSelectDependenciesPreservesIndividualPairs(t *testing.T) {
	first := planning.Change{
		Key: "asset:house->asset:ben-1", Entity: scope.Entity{Type: scope.TypeAsset, ID: "house"}, Valid: true,
		After: map[string]interface{}{"dependency_id": "ben-1", "dependency_entity_type": "asset"},
	}
	second := planning.Change{
		Key: "asset:house->asset:ben-2", Entity: scope.Entity{Type: scope.TypeAsset, ID: "house"}, Valid: true,
		After: map[string]interface{}{"dependency_id": "ben-2", "dependency_entity_type": "asset"},
	}
	args := map[string]interface{}{}
	approved := planning.Plan{
		Options: map[string]interface{}{"mode": dependencyModePaired},
		Changes: []planning.Change{first, second},
	}

	err := selectDependencies(args, approved, []string{second.Key})
	if err != nil {
		t.Fatal(err)
	}
	pairs, err := parseRequestedDependencyPairs(args[dependencyPairs])
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) != 1 || pairs[0].DependencyID != "ben-2" {
		t.Fatalf("selected pairs = %#v, want only ben-2", pairs)
	}
}

func TestPairSameParentGroupsByCollectionAndExcludesSelf(t *testing.T) {
	targets := []scope.Entity{
		{Type: scope.TypeAsset, ID: "shot10-light", Name: "0010-lighting", ParentID: "shot-0010"},
		{Type: scope.TypeAsset, ID: "shot20-light", Name: "0020-lighting", ParentID: "shot-0020"},
		{Type: scope.TypeAsset, ID: "shot30-light", Name: "0030-lighting", ParentID: "shot-0030"},
	}
	dependencies := []scope.Entity{
		{Type: scope.TypeAsset, ID: "shot10-anim", Name: "0010-anim", ParentID: "shot-0010"},
		{Type: scope.TypeAsset, ID: "shot10-fx", Name: "0010-fx", ParentID: "shot-0010"},
		{Type: scope.TypeAsset, ID: "shot10-light", Name: "0010-lighting", ParentID: "shot-0010"},
		{Type: scope.TypeAsset, ID: "shot20-anim", Name: "0020-anim", ParentID: "shot-0020"},
	}

	pairs := pairSameParent(targets, dependencies)

	if len(pairs) != 4 {
		t.Fatalf("pairSameParent() created %d pairs, want 4: %#v", len(pairs), pairs)
	}
	got := map[string]bool{}
	var warnings int
	for _, pair := range pairs {
		if pair.Warning != "" {
			if pair.Target.ID != "shot30-light" || pair.Dependency.ID != "" {
				t.Fatalf("unexpected warning pair: %#v", pair)
			}
			warnings++
			continue
		}
		if pair.Target.ID == pair.Dependency.ID {
			t.Fatalf("self-dependency generated for %s", pair.Target.ID)
		}
		got[pair.Target.ID+"->"+pair.Dependency.ID] = true
	}
	for _, want := range []string{
		"shot10-light->shot10-anim",
		"shot10-light->shot10-fx",
		"shot20-light->shot20-anim",
	} {
		if !got[want] {
			t.Fatalf("missing expected pair %q in %#v", want, got)
		}
	}
	if warnings != 1 {
		t.Fatalf("warnings = %d, want 1", warnings)
	}
}

func TestDependencyPairingStrategyAcceptsSameParent(t *testing.T) {
	strategy, err := dependencyPairingStrategy(map[string]interface{}{
		dependencyPairing: map[string]interface{}{"strategy": dependencyStrategySameParent},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strategy != dependencyStrategySameParent {
		t.Fatalf("strategy = %q, want %q", strategy, dependencyStrategySameParent)
	}
}

func TestPairSameParentMatchesDepartmentSubfoldersWithinEachShot(t *testing.T) {
	targets := []scope.Entity{
		{Type: scope.TypeAsset, ID: "shot10-light", Name: "0010-lighting", ParentID: "s10-light-dir", ParentPath: "Production/SQ01/0010/Lighting"},
		{Type: scope.TypeAsset, ID: "shot20-light", Name: "0020-lighting", ParentID: "s20-light-dir", ParentPath: "Production/SQ01/0020/Lighting"},
		{Type: scope.TypeAsset, ID: "shot30-light", Name: "0030-lighting", ParentID: "s30-light-dir", ParentPath: "Production/SQ01/0030/Lighting"},
	}
	dependencies := []scope.Entity{
		{Type: scope.TypeAsset, ID: "shot10-anim", Name: "0010-anim", ParentID: "s10-anim-dir", ParentPath: "Production/SQ01/0010/Anim"},
		{Type: scope.TypeAsset, ID: "shot10-fx", Name: "0010-fx", ParentID: "s10-fx-dir", ParentPath: "Production/SQ01/0010/FX"},
		{Type: scope.TypeAsset, ID: "shot20-anim", Name: "0020-anim", ParentID: "s20-anim-dir", ParentPath: "Production/SQ01/0020/Anim"},
	}

	pairs := pairSameParent(targets, dependencies)

	if len(pairs) != 4 {
		t.Fatalf("pairSameParent() created %d pairs, want 4: %#v", len(pairs), pairs)
	}
	got := map[string]bool{}
	var warnings int
	for _, pair := range pairs {
		if pair.Warning != "" {
			if pair.Target.ID != "shot30-light" || pair.Dependency.ID != "" {
				t.Fatalf("unexpected warning pair: %#v", pair)
			}
			warnings++
			continue
		}
		got[pair.Target.ID+"->"+pair.Dependency.ID] = true
	}
	for _, want := range []string{
		"shot10-light->shot10-anim",
		"shot10-light->shot10-fx",
		"shot20-light->shot20-anim",
	} {
		if !got[want] {
			t.Fatalf("missing expected pair %q in %#v", want, got)
		}
	}
	if warnings != 1 {
		t.Fatalf("warnings = %d, want 1", warnings)
	}
}

func TestPairSameParentFlatShotsDoNotCrossPairViaSequence(t *testing.T) {
	targets := []scope.Entity{
		{Type: scope.TypeAsset, ID: "shot10-light", Name: "0010-lighting", ParentID: "shot-0010", ParentPath: "Production/SQ01/0010"},
		{Type: scope.TypeAsset, ID: "shot20-light", Name: "0020-lighting", ParentID: "shot-0020", ParentPath: "Production/SQ01/0020"},
		{Type: scope.TypeAsset, ID: "shot30-light", Name: "0030-lighting", ParentID: "shot-0030", ParentPath: "Production/SQ01/0030"},
	}
	dependencies := []scope.Entity{
		{Type: scope.TypeAsset, ID: "shot10-anim", Name: "0010-anim", ParentID: "shot-0010", ParentPath: "Production/SQ01/0010"},
		{Type: scope.TypeAsset, ID: "shot20-anim", Name: "0020-anim", ParentID: "shot-0020", ParentPath: "Production/SQ01/0020"},
	}

	pairs := pairSameParent(targets, dependencies)

	if len(pairs) != 3 {
		t.Fatalf("pairSameParent() created %d pairs, want 3: %#v", len(pairs), pairs)
	}
	for _, pair := range pairs {
		if pair.Target.ID == "shot30-light" {
			if pair.Dependency.ID != "" || pair.Warning == "" {
				t.Fatalf("shot30-light should warn instead of cross-pairing: %#v", pair)
			}
		}
	}
}
