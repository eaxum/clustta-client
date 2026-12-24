package sync_service

import (
	"testing"

	"clustta/internal/project_index"
	"clustta/internal/repository"
)

func TestSharedPersonalHelpers(t *testing.T) {
	if got := sharedOwnerIDFromStudio("shared_personal", "shared-user:owner-123"); got != "owner-123" {
		t.Fatalf("sharedOwnerIDFromStudio = %q, want owner-123", got)
	}
	if got := sharedOwnerIDFromStudio("cloud", "shared-user:owner-123"); got != "" {
		t.Fatalf("sharedOwnerIDFromStudio(cloud) = %q, want empty", got)
	}
	if got := personalRemoteOwnerID("https://api.clustta.com/user/owner-456/MyProject"); got != "owner-456" {
		t.Fatalf("personalRemoteOwnerID = %q, want owner-456", got)
	}
	if got := personalRemoteOwnerID("C:/Projects/Local.clst"); got != "" {
		t.Fatalf("personalRemoteOwnerID(local) = %q, want empty", got)
	}
}

func TestSharedPersonalFiltering(t *testing.T) {
	discovered := []serverProject{
		{ProjectId: "1", ProjectName: "Own", OwnerId: "me", OwnerName: "Me"},
		{ProjectId: "2", ProjectName: "Legacy", OwnerId: "", OwnerName: ""},
		{ProjectId: "3", ProjectName: "SharedA", OwnerId: "alice", OwnerName: "Alice"},
		{ProjectId: "4", ProjectName: "SharedB", OwnerId: "bob", OwnerName: "Bob"},
	}

	personalRemote := filterDiscoveredPersonalProjects(discovered, "me", "")
	if len(personalRemote) != 2 || personalRemote[0].ProjectId != "1" || personalRemote[1].ProjectId != "2" {
		t.Fatalf("unexpected personal remote projects: %+v", personalRemote)
	}

	aliceRemote := filterDiscoveredPersonalProjects(discovered, "me", "alice")
	if len(aliceRemote) != 1 || aliceRemote[0].ProjectId != "3" {
		t.Fatalf("unexpected alice remote projects: %+v", aliceRemote)
	}

	local := []projectindex.LocalListing{
		{Project: repository.ProjectInfo{Id: "l1", Remote: "C:/Local/Offline.clst"}},
		{Project: repository.ProjectInfo{Id: "l2", Remote: "https://api.clustta.com/user/me/Mine"}},
		{Project: repository.ProjectInfo{Id: "l3", Remote: "https://api.clustta.com/user/alice/SharedA"}},
	}

	personalLocal := filterLocalListingsForPersonalScope(local, "me", "")
	if len(personalLocal) != 2 || personalLocal[0].Project.Id != "l1" || personalLocal[1].Project.Id != "l2" {
		t.Fatalf("unexpected personal local projects: %+v", personalLocal)
	}

	aliceLocal := filterLocalListingsForPersonalScope(local, "me", "alice")
	if len(aliceLocal) != 1 || aliceLocal[0].Project.Id != "l3" {
		t.Fatalf("unexpected alice local projects: %+v", aliceLocal)
	}
}
