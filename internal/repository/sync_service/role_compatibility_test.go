package sync_service

import (
	"clustta/internal/compatibility"
	"clustta/internal/repository/models"
	"testing"
)

func TestApplyRoleCompatibilityUsesLegacyBuiltInScope(t *testing.T) {
	data := ProjectData{Roles: []models.Role{
		{Name: "Admin"},
		{Name: "Production Manager"},
		{Name: "Artist"},
	}}

	applyRoleCompatibility(&data, compatibility.PreviousAPIVersion)

	if !data.Roles[0].ProjectWideScope || !data.Roles[0].PurgeTrash {
		t.Fatal("expected legacy Admin to retain project-wide purge permissions")
	}
	if !data.Roles[1].ProjectWideScope || data.Roles[1].PurgeTrash {
		t.Fatal("expected legacy Production Manager to receive project-wide scope only")
	}
	if data.Roles[2].ProjectWideScope || data.Roles[2].PurgeTrash {
		t.Fatal("expected custom legacy role to remain scoped")
	}
}

func TestApplyRoleCompatibilityPreservesAPI3Values(t *testing.T) {
	data := ProjectData{Roles: []models.Role{{Name: "Admin"}}}

	applyRoleCompatibility(&data, compatibility.CurrentAPIVersion)

	if data.Roles[0].ProjectWideScope || data.Roles[0].PurgeTrash {
		t.Fatal("expected API 3 role values to remain authoritative")
	}
}
