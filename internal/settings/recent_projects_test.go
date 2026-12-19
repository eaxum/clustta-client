package settings

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func TestStarredItemsReadLegacySettings(t *testing.T) {
	var settings Settings
	err := json.Unmarshal([]byte(`{"favorite_items":[{"id":"asset","project_id":"project"}]}`), &settings)
	if err != nil {
		t.Fatal(err)
	}
	if len(settings.StarredItems) != 1 || settings.StarredItems[0].ID != "asset" {
		t.Fatal("existing starred items were not preserved")
	}
}

func TestRecordRecentProjectEntry(t *testing.T) {
	settings := Settings{RecentProjects: map[string][]string{"Studio A": {"legacy"}}}
	first := RecentProjectEntry{ID: "project", Name: "First", StudioName: "Studio A", StudioID: "a", OpenedAt: "2026-12-19T08:00:00Z"}
	second := RecentProjectEntry{ID: "project", Name: "Second", StudioName: "Studio B", StudioID: "b", OpenedAt: "2026-12-19T08:01:00Z"}
	recordRecentProjectEntry(&settings, first)
	recordRecentProjectEntry(&settings, second)
	first.Name = "Renamed"
	first.OpenedAt = "2026-12-19T08:02:00Z"
	ids := recordRecentProjectEntry(&settings, first)
	if !reflect.DeepEqual(ids, []string{"project", "legacy"}) {
		t.Fatalf("legacy studio history was not preserved: %v", ids)
	}
	if !reflect.DeepEqual(settings.RecentProjectEntries, []RecentProjectEntry{first, second}) {
		t.Fatalf("cross-studio history has incorrect order or duplicate entries: %v", settings.RecentProjectEntries)
	}
	for index := 0; index < maxRecentProjects; index++ {
		recordRecentProjectEntry(&settings, RecentProjectEntry{ID: fmt.Sprint(index), StudioName: "Studio A"})
	}
	if len(settings.RecentProjectEntries) != maxRecentProjects || len(settings.RecentProjects["Studio A"]) != maxRecentProjects {
		t.Fatal("recent project history exceeded its limit")
	}
}

func TestRemoveRecentProjectEntry(t *testing.T) {
	first := RecentProjectEntry{ID: "project", URI: "old-path", StudioName: "Studio A", StudioID: "a"}
	second := RecentProjectEntry{ID: "project", StudioName: "Studio B", StudioID: "b"}
	settings := Settings{
		RecentProjects:       map[string][]string{"Studio A": {"project", "old-path", "other"}, "Studio B": {"project"}},
		RecentProjectEntries: []RecentProjectEntry{first, second},
	}
	ids := removeRecentProjectEntry(&settings, first)
	if !reflect.DeepEqual(ids, []string{"other"}) || !reflect.DeepEqual(settings.RecentProjectEntries, []RecentProjectEntry{second}) {
		t.Fatal("removed project was retained in recent history")
	}
	if !reflect.DeepEqual(settings.RecentProjects["Studio B"], []string{"project"}) {
		t.Fatal("a project in another studio was removed")
	}
}
