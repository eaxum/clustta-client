package services

import (
	"reflect"
	"testing"

	"clustta/internal/extensions"
	"clustta/internal/integrations"
)

func TestResolveAssetNameFromTemplateUsesFinalFilenameSegment(t *testing.T) {
	dirStructure := integrations.DirectoryStructure{
		Style: "lowercase",
		Paths: map[string]interface{}{
			"asset": map[string]interface{}{
				"template": "assets/<CollectionType>s/<Asset>/<Asset>_<AssetType><TemplateExtension>",
			},
		},
	}
	parentCollection := integrations.ExternalCollection{
		ID:   "asset-hero",
		Name: "Hero",
		Type: "Character",
	}
	asset := integrations.ExternalAsset{
		Name:      "Modeling",
		AssetType: "Modeling",
	}

	name := resolveAssetNameFromTemplate("Modeling", parentCollection, asset, map[string]integrations.ExternalCollection{}, dirStructure, ".etx")

	if name != "hero_modeling" {
		t.Fatalf("expected hero_modeling, got %q", name)
	}
}

func TestResolveAssetNameFromTemplateFallsBackWhenNoAssetTemplateMatches(t *testing.T) {
	dirStructure := integrations.DirectoryStructure{
		Style: "lowercase",
		Paths: map[string]interface{}{
			"shot": map[string]interface{}{
				"template": "shots/<Shot>/<AssetType><TemplateExtension>",
			},
		},
	}
	parentCollection := integrations.ExternalCollection{
		ID:   "asset-hero",
		Name: "Hero",
		Type: "Character",
	}
	asset := integrations.ExternalAsset{
		Name:      "Modeling",
		AssetType: "Modeling",
	}

	name := resolveAssetNameFromTemplate("Modeling", parentCollection, asset, map[string]integrations.ExternalCollection{}, dirStructure, ".etx")

	if name != "Modeling" {
		t.Fatalf("expected fallback Modeling, got %q", name)
	}
}

func TestResolveCollectionPathUsesCategoryMetadata(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		Style: "lowercase",
		Paths: map[string]interface{}{
			"asset": map[string]interface{}{
				"template": "Assets/<CollectionType>/<Category>/<Asset>/<OutputName><TemplateExtension>",
			},
		},
	}
	collection := integrations.ExternalCollection{
		Name:       "Chair",
		Type:       "Props",
		EntityType: "asset",
		Metadata: map[string]interface{}{
			"Category": "Furniture",
		},
	}

	path := resolveCollectionPath(collection, map[string]integrations.ExternalCollection{}, directoryStructure)

	if path != "/Assets/props/furniture/chair/" {
		t.Fatalf("expected category collection path, got %q", path)
	}
}

func TestResolveCollectionPathOmitsEmptyCategory(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		Style: "lowercase",
		Paths: map[string]interface{}{
			"asset": map[string]interface{}{
				"template": "Assets/<CollectionType>/<Category>/<Asset>/<OutputName><TemplateExtension>",
			},
		},
	}
	collection := integrations.ExternalCollection{
		Name: "Ball",
		Type: "Props",
		Metadata: map[string]interface{}{
			"category": "",
		},
	}

	path := resolveCollectionPath(collection, map[string]integrations.ExternalCollection{}, directoryStructure)

	if path != "/Assets/props/ball/" {
		t.Fatalf("expected flat collection path, got %q", path)
	}
}

func TestResolveCollectionPathTrimsHierarchyNames(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		Style: "lowercase",
		Paths: map[string]interface{}{
			"shot": map[string]interface{}{
				"template": "Episodes/<Episode>/<Sequence>/<Shot>/<AssetType><TemplateExtension>",
			},
		},
	}
	episode := integrations.ExternalCollection{
		ID:   "episode",
		Name: "070-the chase ",
		Type: "episode",
	}
	sequence := integrations.ExternalCollection{
		ID:       "sequence",
		ParentID: "episode",
		Name:     "0010 ",
		Type:     "sequence",
	}
	shot := integrations.ExternalCollection{
		ID:       "shot",
		ParentID: "sequence",
		Name:     " 0020 ",
		Type:     "shot",
	}
	collections := map[string]integrations.ExternalCollection{
		episode.ID:  episode,
		sequence.ID: sequence,
		shot.ID:     shot,
	}

	episodePath := resolveCollectionPath(episode, collections, directoryStructure)
	sequencePath := resolveCollectionPath(sequence, collections, directoryStructure)
	shotPath := resolveCollectionPath(shot, collections, directoryStructure)

	if episodePath != "/Episodes/070-the chase/" {
		t.Fatalf("unexpected episode path %q", episodePath)
	}
	if sequencePath != "/Episodes/070-the chase/0010/" {
		t.Fatalf("unexpected sequence path %q", sequencePath)
	}
	if shotPath != "/Episodes/070-the chase/0010/0020/" {
		t.Fatalf("unexpected shot path %q", shotPath)
	}
}

func TestResolveEditPathsWithOptionalEpisode(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		Style: "lowercase",
		Paths: map[string]interface{}{
			"edit": map[string]interface{}{
				"template": "Episodes/<Episode>/Edits/<Edit>/<OutputName><TemplateExtension>",
			},
		},
	}
	episode := integrations.ExternalCollection{
		ID:   "episode",
		Name: "EP01",
		Type: "episode",
	}
	edit := integrations.ExternalCollection{
		ID:       "edit",
		ParentID: episode.ID,
		Name:     "Director Cut",
		Type:     "edit",
	}
	collections := map[string]integrations.ExternalCollection{
		episode.ID: episode,
		edit.ID:    edit,
	}

	path := resolveCollectionPath(edit, collections, directoryStructure)

	if path != "/Episodes/ep01/Edits/director cut/" {
		t.Fatalf("unexpected edit path %q", path)
	}
}

func TestResolveEditTaskOutput(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		Style: "kebab-case",
		Paths: map[string]interface{}{
			"edit": map[string]interface{}{
				"template": "Edits/<Edit>/<OutputName><TemplateExtension>",
				"task_outputs": map[string]interface{}{
					"Edit": "<Edit>-master",
				},
			},
		},
	}
	parent := integrations.ExternalCollection{Name: "Director Cut", Type: "edit"}
	asset := integrations.ExternalAsset{Name: "Edit", AssetType: "Edit"}

	path := resolveAssetParentPathFromTemplate("/Edits/director-cut/", parent, asset, nil, directoryStructure, ".blend")
	name := resolveAssetNameFromTemplate("Edit", parent, asset, nil, directoryStructure, ".blend")

	if path != "/Edits/director-cut/" {
		t.Fatalf("unexpected edit task parent path %q", path)
	}
	if name != "director-cut-master" {
		t.Fatalf("unexpected edit task name %q", name)
	}
}

func TestWithDefaultDirectoryPathsUsesManifestDefaultPresetAndPreservesCustomPaths(t *testing.T) {
	mapping := &extensions.MappingSpec{
		DefaultPreset: "scenes",
		DefaultStyle:  "kebab-case",
		Presets: []extensions.MappingPresetSpec{
			{
				ID:   "scenes",
				Name: "Scenes",
				Templates: []extensions.MappingTemplateSpec{
					{
						ID:         "scene",
						Name:       "Scenes",
						Icon:       "clapperboard",
						EntityType: "scene",
						Template:   "Scenes/<Scene>/<OutputName><TemplateExtension>",
					},
				},
			},
		},
	}

	hydrated := withDefaultDirectoryPaths(integrations.DirectoryStructure{}, mapping)
	if hydrated.Preset != "scenes" || hydrated.Style != "kebab-case" {
		t.Fatalf("expected manifest preset and style, got %#v", hydrated)
	}
	sceneCfg, ok := hydrated.Paths["scene"].(map[string]interface{})
	if !ok || sceneCfg["entity_type"] != "scene" || sceneCfg["template"] != "Scenes/<Scene>/<OutputName><TemplateExtension>" {
		t.Fatalf("unexpected hydrated scene path: %#v", hydrated.Paths["scene"])
	}

	custom := integrations.DirectoryStructure{
		Preset: "custom",
		Style:  "uppercase",
		Paths: map[string]interface{}{
			"asset": map[string]interface{}{
				"template": "Custom/<Asset>/<OutputName><TemplateExtension>",
			},
		},
	}
	preserved := withDefaultDirectoryPaths(custom, mapping)
	if preserved.Preset != "custom" || preserved.Style != "uppercase" || len(preserved.Paths) != 1 {
		t.Fatalf("expected custom directory structure to remain unchanged: %#v", preserved)
	}
	if !reflect.DeepEqual(preserved.Paths["asset"], custom.Paths["asset"]) {
		t.Fatal("custom asset path was replaced")
	}
}

func TestWithDefaultDirectoryPathsPreservesExplicitEmptyPaths(t *testing.T) {
	mapping := &extensions.MappingSpec{
		DefaultPreset: "assets",
		Presets: []extensions.MappingPresetSpec{
			{
				ID: "assets",
				Templates: []extensions.MappingTemplateSpec{
					{ID: "asset", EntityType: "asset", Template: "Assets/<Asset>"},
				},
			},
		},
	}
	directoryStructure := integrations.DirectoryStructure{
		Preset: "custom",
		Paths:  map[string]interface{}{},
	}

	got := withDefaultDirectoryPaths(directoryStructure, mapping)

	if got.Paths == nil || len(got.Paths) != 0 {
		t.Fatalf("expected explicit empty paths to remain empty, got %#v", got.Paths)
	}
}

func TestFilterExternalCollectionsUsesConfiguredEntityScope(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		Paths: map[string]interface{}{
			"asset": map[string]interface{}{
				"entity_type": "asset",
				"template":    "Assets/<CollectionType>/<Asset>",
			},
		},
	}
	collections := []integrations.ExternalCollection{
		{ID: "asset-type-character", Name: "Character", Type: "folder", EntityType: "folder"},
		{ID: "hero", ParentID: "asset-type-character", Name: "Hero", Type: "Character", EntityType: "asset"},
		{ID: "sequence", Name: "SQ01", Type: "sequence", EntityType: "sequence"},
		{ID: "shot", ParentID: "sequence", Name: "SH010", Type: "shot", EntityType: "shot"},
		{ID: "edit", Name: "Director Cut", Type: "edit", EntityType: "edit"},
	}
	collectionByID := make(map[string]integrations.ExternalCollection)
	for _, collection := range collections {
		collectionByID[collection.ID] = collection
	}

	included, excluded := filterExternalCollections(collections, collectionByID, directoryStructure)

	if got := collectionIDs(included); !reflect.DeepEqual(got, []string{"asset-type-character", "hero"}) {
		t.Fatalf("unexpected included collections: %#v", got)
	}
	if got := collectionIDs(excluded); !reflect.DeepEqual(got, []string{"sequence", "shot", "edit"}) {
		t.Fatalf("unexpected excluded collections: %#v", got)
	}
}

func TestFilterExternalCollectionsIncludesUnmappedEntities(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		IncludeUnmappedEntities: true,
		Paths:                   map[string]interface{}{},
	}
	collections := []integrations.ExternalCollection{
		{ID: "scene", Name: "Opening", Type: "scene", EntityType: "scene"},
	}
	collectionByID := map[string]integrations.ExternalCollection{"scene": collections[0]}

	included, excluded := filterExternalCollections(collections, collectionByID, directoryStructure)

	if !reflect.DeepEqual(collectionIDs(included), []string{"scene"}) || len(excluded) != 0 {
		t.Fatalf("expected unmatched scene to be included, got included=%#v excluded=%#v", included, excluded)
	}
}

func TestFilterExternalCollectionsSupportsAllEntityTemplate(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		Paths: map[string]interface{}{
			"all": map[string]interface{}{
				"entity_type": "all",
				"template":    "External/<CollectionType>",
			},
		},
	}
	collections := []integrations.ExternalCollection{
		{ID: "edit", Name: "Director Cut", Type: "edit", EntityType: "edit"},
	}
	collectionByID := map[string]integrations.ExternalCollection{"edit": collections[0]}

	included, excluded := filterExternalCollections(collections, collectionByID, directoryStructure)

	if !reflect.DeepEqual(collectionIDs(included), []string{"edit"}) || len(excluded) != 0 {
		t.Fatalf("expected all template to include edit, got included=%#v excluded=%#v", included, excluded)
	}
}

func collectionIDs(collections []integrations.ExternalCollection) []string {
	ids := make([]string, 0, len(collections))
	for _, collection := range collections {
		ids = append(ids, collection.ID)
	}
	return ids
}

func TestResolveStairwayScenePathsWithoutKitsuHardcoding(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		Style: "kebab-case",
		Paths: map[string]interface{}{
			"scene": map[string]interface{}{
				"entity_type": "scene",
				"template":    "Scenes/<Scene>/<OutputName><TemplateExtension>",
				"task_outputs": map[string]interface{}{
					"Animation": "<Scene>-anim",
				},
			},
		},
	}
	scene := integrations.ExternalCollection{
		ID:   "scene-1",
		Name: "Opening Gate",
		Type: "scene",
	}
	collections := map[string]integrations.ExternalCollection{
		scene.ID: scene,
	}
	asset := integrations.ExternalAsset{
		Name:      "Animate",
		AssetType: "Animation",
	}

	if got := resolveCollectionPath(scene, collections, directoryStructure); got != "/Scenes/opening-gate/" {
		t.Fatalf("unexpected scene collection path %q", got)
	}
	if got := resolveAssetParentPathFromTemplate("/fallback/", scene, asset, collections, directoryStructure, ".blend"); got != "/Scenes/opening-gate/" {
		t.Fatalf("unexpected scene parent path %q", got)
	}
	if got := resolveAssetNameFromTemplate("Animate", scene, asset, collections, directoryStructure, ".blend"); got != "opening-gate-anim" {
		t.Fatalf("unexpected scene task output name %q", got)
	}
}

func TestSupportsStatusMapping(t *testing.T) {
	if !supportsStatusMapping(integrations.IntegrationInfo{}) {
		t.Fatal("expected nil mapping metadata to default statusMapping to true")
	}

	disabledInfo := integrations.IntegrationInfo{
		Mapping: &extensions.MappingSpec{
			Capabilities: extensions.MappingCapabilitiesSpec{StatusMapping: false},
		},
	}
	if supportsStatusMapping(disabledInfo) {
		t.Fatal("expected statusMapping: false to disable status push")
	}

	enabledInfo := integrations.IntegrationInfo{
		Mapping: &extensions.MappingSpec{
			Capabilities: extensions.MappingCapabilitiesSpec{StatusMapping: true},
		},
	}
	if !supportsStatusMapping(enabledInfo) {
		t.Fatal("expected statusMapping: true to allow status push")
	}
}

func TestResolveCollectionPathTrimsAssetAndCategoryNames(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		Style: "kebab-case",
		Paths: map[string]interface{}{
			"asset": map[string]interface{}{
				"template": "Assets/<CollectionType>/<Category>/<Asset>/<OutputName><TemplateExtension>",
			},
		},
	}
	collection := integrations.ExternalCollection{
		Name: " Chair ",
		Type: " Props ",
		Metadata: map[string]interface{}{
			"Category": " Furniture ",
		},
	}

	path := resolveCollectionPath(collection, nil, directoryStructure)

	if path != "/Assets/props/furniture/chair/" {
		t.Fatalf("unexpected asset collection path %q", path)
	}
}

func TestResolveAssetParentPathUsesCategoryAfterAsset(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		Style: "kebab-case",
		Paths: map[string]interface{}{
			"asset": map[string]interface{}{
				"template": "Assets/<CollectionType>s/<Asset>/<Category>/<OutputName><TemplateExtension>",
			},
		},
	}
	collection := integrations.ExternalCollection{
		Name: "Broom",
		Type: "Prop",
		Metadata: map[string]interface{}{
			"Category": "Interactive Props",
		},
	}
	asset := integrations.ExternalAsset{Name: "Modeling", AssetType: "Modeling"}

	path := resolveAssetParentPathFromTemplate("/Assets/props/broom/", collection, asset, nil, directoryStructure, ".blend")

	if path != "/Assets/props/broom/interactive-props/" {
		t.Fatalf("expected category task-output path, got %q", path)
	}
}

func TestResolveAssetParentPathOmitsMissingCategory(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		Style: "lowercase",
		Paths: map[string]interface{}{
			"asset": map[string]interface{}{
				"template": "Assets/<CollectionType>s/<Asset>/<Category>/<OutputName><TemplateExtension>",
			},
		},
	}
	collection := integrations.ExternalCollection{Name: "Broom Stick", Type: "Prop"}
	asset := integrations.ExternalAsset{Name: "Modeling", AssetType: "Modeling"}

	path := resolveAssetParentPathFromTemplate("/Assets/props/broom-stick/", collection, asset, nil, directoryStructure, ".blend")

	if path != "/Assets/props/broom stick/" {
		t.Fatalf("expected flat task-output path, got %q", path)
	}
}

func TestReplaceCategoryVariableSupportsStructuredMetadata(t *testing.T) {
	collection := integrations.ExternalCollection{
		Metadata: map[string]interface{}{
			"Category": map[string]interface{}{"name": "Interactive Props"},
		},
	}

	resolved := replaceCategoryVariable("<Category>", collection, "kebab-case")

	if resolved != "interactive-props" {
		t.Fatalf("expected structured category metadata, got %q", resolved)
	}
}

func TestBuildInboundStatusMappingsReversesOutboundMappings(t *testing.T) {
	got := buildInboundStatusMappings(map[string]string{
		"local-todo": "kitsu-todo",
		"local-wip":  "kitsu-wip",
		"":           "ignored-external",
		"ignored":    "",
	})

	want := map[string]string{
		"kitsu-todo": "local-todo",
		"kitsu-wip":  "local-wip",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected inbound status mappings: got %#v want %#v", got, want)
	}
}

func TestBuildInboundStatusMappingsExcludesAmbiguousExternalStatuses(t *testing.T) {
	got := buildInboundStatusMappings(map[string]string{
		"local-wip":    "kitsu-in-progress",
		"local-review": "kitsu-in-progress",
		"local-done":   "kitsu-done",
	})

	want := map[string]string{
		"kitsu-done": "local-done",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected inbound status mappings: got %#v want %#v", got, want)
	}
}

func TestIsTaskOutputEnabledDefaultsToEnabled(t *testing.T) {
	parent := integrations.ExternalCollection{Type: "Shot"}
	asset := integrations.ExternalAsset{AssetType: "Lighting"}
	directoryStructure := integrations.DirectoryStructure{
		Paths: map[string]interface{}{
			"shot": map[string]interface{}{
				"template": "Shots/<Shot>/<OutputName><TemplateExtension>",
			},
		},
	}

	if !isTaskOutputEnabled(parent, asset, directoryStructure) {
		t.Fatal("expected task output without an explicit selection to be enabled")
	}
}

func TestIsTaskOutputEnabledUsesCaseInsensitiveTaskSelection(t *testing.T) {
	parent := integrations.ExternalCollection{Type: "Shot"}
	asset := integrations.ExternalAsset{AssetType: "Lighting"}
	directoryStructure := integrations.DirectoryStructure{
		Paths: map[string]interface{}{
			"shot": map[string]interface{}{
				"template": "Shots/<Shot>/<OutputName><TemplateExtension>",
				"task_output_enabled": map[string]interface{}{
					"lighting": false,
				},
			},
		},
	}

	if isTaskOutputEnabled(parent, asset, directoryStructure) {
		t.Fatal("expected disabled task output to be excluded")
	}
}

func TestBuildPreviewItemsPreservesActionStates(t *testing.T) {
	collections := []integrations.SyncCollection{
		{ExternalID: "create-collection", ExternalName: "Create", CollectionPath: "/create/", Action: "create", Selected: true},
		{ExternalID: "link-collection", ExternalName: "Link", CollectionPath: "/link/", Action: "link", Selected: true},
		{ExternalID: "skip-collection", ExternalName: "Skip", CollectionPath: "/skip/", Action: "skip"},
	}
	assets := []integrations.SyncAsset{
		{ExternalID: "create-asset", ExternalName: "Create asset", CollectionPath: "/create/", Action: "create", Selected: true},
		{ExternalID: "link-asset", ExternalName: "Link asset", CollectionPath: "/link/", Action: "link", Selected: true},
		{ExternalID: "skip-asset", ExternalName: "Skip asset", CollectionPath: "/skip/", Action: "skip"},
	}

	items := buildPreviewItems(collections, assets)
	actions := make(map[string]string)
	for _, item := range items {
		if item.ExternalID != "" {
			actions[item.ExternalID] = item.Action
		}
	}

	want := map[string]string{
		"create-collection": "create",
		"link-collection":   "link",
		"skip-collection":   "skip",
		"create-asset":      "create",
		"link-asset":        "link",
		"skip-asset":        "skip",
	}
	if !reflect.DeepEqual(actions, want) {
		t.Fatalf("unexpected preview actions: got %#v want %#v", actions, want)
	}
}

func TestBuildPreviewItemsUsesResolvedCollectionName(t *testing.T) {
	collections := []integrations.SyncCollection{
		{
			ExternalID:     "collection-1",
			ExternalName:   "Broom Stick",
			CollectionPath: "/assets/props/broom-stick/",
			Action:         "create",
		},
	}

	items := buildPreviewItems(collections, nil)
	for _, item := range items {
		if item.ExternalID == "collection-1" {
			if item.Name != "broom-stick" {
				t.Fatalf("expected resolved collection name broom-stick, got %q", item.Name)
			}
			return
		}
	}
	t.Fatal("expected collection preview item")
}

func TestBuildPreviewItemsSortsAlphabetically(t *testing.T) {
	collections := []integrations.SyncCollection{
		{ExternalID: "zebra", ExternalName: "Zebra", CollectionPath: "/zebra/"},
		{ExternalID: "alpha", ExternalName: "alpha", CollectionPath: "/alpha/"},
		{ExternalID: "item-10", ExternalName: "item-10", CollectionPath: "/item-10/"},
		{ExternalID: "item-2", ExternalName: "item-2", CollectionPath: "/item-2/"},
	}

	items := buildPreviewItems(collections, nil)
	names := make([]string, 0, len(items))
	for _, item := range items {
		if !item.IsVirtual {
			names = append(names, item.Name)
		}
	}

	want := []string{"alpha", "item-10", "item-2", "zebra"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("unexpected preview order: got %#v want %#v", names, want)
	}
}

func TestFindMatchingPathConfigDeterministicCustomEpisodeTemplate(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		Style: "lowercase",
		Paths: map[string]interface{}{
			"shot": map[string]interface{}{
				"entity_type": "shot",
				"template":    "Episodes/<Episode>/<Sequence>/<Shot>/<OutputName><TemplateExtension>",
			},
			"template_123": map[string]interface{}{
				"template": "Episodes/<Episode>/<OutputName><TemplateExtension>",
				"task_outputs": map[string]interface{}{
					"Storyboard": "<Episode>-sb",
				},
				"task_output_enabled": map[string]interface{}{
					"Layout": false,
				},
			},
		},
	}

	episode := integrations.ExternalCollection{
		ID:   "ep-1",
		Name: "EP01",
		Type: "episode",
	}
	collections := map[string]integrations.ExternalCollection{
		episode.ID: episode,
	}
	storyboardAsset := integrations.ExternalAsset{
		Name:      "Storyboard",
		AssetType: "Storyboard",
	}
	layoutAsset := integrations.ExternalAsset{
		Name:      "Layout",
		AssetType: "Layout",
	}

	for i := 0; i < 50; i++ {
		if got := resolveCollectionPath(episode, collections, directoryStructure); got != "/Episodes/ep01/" {
			t.Fatalf("iteration %d: unexpected episode collection path %q", i, got)
		}
		if got := resolveAssetParentPathFromTemplate("/fallback/", episode, storyboardAsset, collections, directoryStructure, ".blend"); got != "/Episodes/ep01/" {
			t.Fatalf("iteration %d: unexpected episode asset parent path %q", i, got)
		}
		if got := resolveTaskOutputName(episode, storyboardAsset, collections, directoryStructure, ".blend"); got != "ep01-sb" {
			t.Fatalf("iteration %d: unexpected episode task output name %q", i, got)
		}
		if got := resolveAssetNameFromTemplate("Storyboard", episode, storyboardAsset, collections, directoryStructure, ".blend"); got != "ep01-sb" {
			t.Fatalf("iteration %d: unexpected episode asset name %q", i, got)
		}
		if isTaskOutputEnabled(episode, layoutAsset, directoryStructure) {
			t.Fatalf("iteration %d: expected disabled layout task output for episode", i)
		}
	}
}

func TestFindMatchingPathConfigExplicitEntityTypeOverridesPlaceholders(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		Style: "lowercase",
		Paths: map[string]interface{}{
			"asset": map[string]interface{}{
				"entity_type": "asset",
				"template":    "Assets/<Asset>/<OutputName><TemplateExtension>",
			},
			"shot": map[string]interface{}{
				"entity_type": "shot",
				"template":    "Episodes/<Episode>/<Sequence>/<Shot>/<OutputName><TemplateExtension>",
			},
			"template_ep": map[string]interface{}{
				"entity_type": "episode",
				"template":    "Episodes/<Episode>/<Sequence>/<OutputName><TemplateExtension>",
			},
			"template_scene": map[string]interface{}{
				"entity_type": "scene",
				"template":    "Scenes/<Asset>/<OutputName><TemplateExtension>",
			},
		},
	}

	epConfig := findMatchingPathConfig("episode", directoryStructure)
	if epConfig == nil || epConfig["entity_type"] != "episode" {
		t.Fatalf("expected explicit episode template, got %#v", epConfig)
	}

	sceneConfig := findMatchingPathConfig("scene", directoryStructure)
	if sceneConfig == nil || sceneConfig["entity_type"] != "scene" {
		t.Fatalf("expected explicit scene template, got %#v", sceneConfig)
	}

	charConfig := findMatchingPathConfig("Character", directoryStructure)
	if charConfig == nil || charConfig["entity_type"] != "asset" {
		t.Fatalf("expected asset fallback template for Character, got %#v", charConfig)
	}
}

func TestResolveCollectionPathTrimsHierarchyNamesWithTypedShotTemplate(t *testing.T) {
	directoryStructure := integrations.DirectoryStructure{
		Style: "lowercase",
		Paths: map[string]interface{}{
			"shot": map[string]interface{}{
				"entity_type": "shot",
				"template":    "Episodes/<Episode>/<Sequence>/<Shot>/<AssetType><TemplateExtension>",
			},
		},
	}
	episode := integrations.ExternalCollection{
		ID:   "episode",
		Name: "070-the chase ",
		Type: "episode",
	}
	sequence := integrations.ExternalCollection{
		ID:       "sequence",
		ParentID: "episode",
		Name:     "0010 ",
		Type:     "sequence",
	}
	shot := integrations.ExternalCollection{
		ID:       "shot",
		ParentID: "sequence",
		Name:     " 0020 ",
		Type:     "shot",
	}
	collections := map[string]integrations.ExternalCollection{
		episode.ID:  episode,
		sequence.ID: sequence,
		shot.ID:     shot,
	}

	if got := resolveCollectionPath(episode, collections, directoryStructure); got != "/Episodes/070-the chase/" {
		t.Fatalf("unexpected episode path %q", got)
	}
	if got := resolveCollectionPath(sequence, collections, directoryStructure); got != "/Episodes/070-the chase/0010/" {
		t.Fatalf("unexpected sequence path %q", got)
	}
	if got := resolveCollectionPath(shot, collections, directoryStructure); got != "/Episodes/070-the chase/0010/0020/" {
		t.Fatalf("unexpected shot path %q", got)
	}
}
