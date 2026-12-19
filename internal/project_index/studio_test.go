package projectindex

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"clustta/internal/auth_service"
	"clustta/internal/repository"
	"clustta/internal/settings"

	"github.com/jmoiron/sqlx"
	"github.com/zalando/go-keyring"
)

func activateCatalogTestAccount(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	keyring.MockInit()
	auth_service.ResetAccountCache()
	t.Cleanup(func() {
		auth_service.ResetAccountCache()
		keyring.MockInit()
	})
	t.Cleanup(Reset)
	if err := auth_service.AddAccountToken(auth_service.NewOfflineAccountToken()); err != nil {
		t.Fatal(err)
	}
	return auth_service.OfflineUserID
}

func TestStudioSnapshotPreservesOfflineMembershipAndReconcilesRevocation(t *testing.T) {
	account := activateCatalogTestAccount(t)
	root := t.TempDir()
	databasePath := filepath.Join(root, "test.clst")
	createProjectIndexFixture(t, databasePath, root)
	canonical, fingerprint, err := LocalFingerprint(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	remote := repository.ProjectInfo{Id: "project", Name: "Project", HasRemote: true, Remote: "https://studio.example/project", IsTracked: true}
	local := remote
	local.Uri = canonical
	local.WorkingDirectory = root
	local.IsDownloaded = true

	refresh, previous, err := BeginStudioRefresh(account, "studio", "Studio")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := FinishStudioRefresh(refresh, StudioRefreshResult{
		Remote: []repository.ProjectInfo{remote}, RemoteSuccess: true, LocalSuccess: true, LocalRoot: root, PreviousLocal: previous,
		Local: []LocalListing{{DatabasePath: canonical, Project: local, Fingerprint: fingerprint}},
	})
	if err != nil || !snapshot.Available || len(snapshot.Projects) != 1 || !snapshot.Projects[0].IsDownloaded {
		t.Fatalf("unexpected initial snapshot: %#v, %v", snapshot, err)
	}
	Reset()
	snapshot, err = ReadCachedStudioProjects(account, "studio", "Studio")
	if err != nil || len(snapshot.Projects) != 1 || !snapshot.Projects[0].IsDownloaded {
		t.Fatalf("unexpected persisted snapshot: %#v, %v", snapshot, err)
	}
	refresh, previous, err = BeginStudioRefresh(account, "studio", "Studio")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err = FinishStudioRefresh(refresh, StudioRefreshResult{RefreshError: "offline"})
	if err != nil || !snapshot.Stale || len(snapshot.Projects) != 1 {
		t.Fatalf("offline refresh discarded membership: %#v, %v", snapshot, err)
	}
	refresh, previous, err = BeginStudioRefresh(account, "studio", "Studio")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err = FinishStudioRefresh(refresh, StudioRefreshResult{RemoteSuccess: true})
	if err != nil || !snapshot.Available || len(snapshot.Projects) != 0 || snapshot.Stale {
		t.Fatalf("authoritative empty list was not reconciled: %#v, %v", snapshot, err)
	}
	_, previous, err = BeginStudioRefresh(account, "studio", "Studio")
	if err != nil || len(previous) != 1 {
		t.Fatalf("remote reconciliation lost the local replica: %#v, %v", previous, err)
	}
}

func TestSupersededStudioRefreshCannotReplaceNewerSnapshot(t *testing.T) {
	account := activateCatalogTestAccount(t)
	old, _, err := BeginStudioRefresh(account, "studio", "Studio")
	if err != nil {
		t.Fatal(err)
	}
	current, _, err := BeginStudioRefresh(account, "studio", "Studio")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = FinishStudioRefresh(old, StudioRefreshResult{RemoteSuccess: true}); err == nil {
		t.Fatal("superseded refresh was committed")
	}
	project := repository.ProjectInfo{Id: "new", Name: "New", HasRemote: true}
	if _, err = FinishStudioRefresh(current, StudioRefreshResult{RemoteSuccess: true, Remote: []repository.ProjectInfo{project}}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := ReadCachedStudioProjects(account, "studio", "Studio")
	if err != nil || len(snapshot.Projects) != 1 || snapshot.Projects[0].Id != "new" {
		t.Fatalf("new snapshot was not retained: %#v, %v", snapshot, err)
	}
	pending, _, err := BeginStudioRefresh(account, "studio", "Studio")
	if err != nil {
		t.Fatal(err)
	}
	Reset()
	if _, err = FinishStudioRefresh(pending, StudioRefreshResult{RemoteSuccess: true}); err == nil {
		t.Fatal("refresh survived account generation reset")
	}
}

func TestReadCachedStudiosReturnsPersistedDirectory(t *testing.T) {
	account := activateCatalogTestAccount(t)
	activation := activationGeneration.Load()
	expected := []settings.Studio{
		{Name: "Personal", Url: "local"},
		{Id: "studio-1", Name: "Studio One", Url: "https://studio.example", Active: true, HostingMode: "cloud"},
	}
	err := withAccountIndex(account, activation, func(db *sqlx.DB) error {
		_, writeErr := writeStudioDirectory(db, expected, time.Now().UTC(), true)
		return writeErr
	})
	if err != nil {
		t.Fatal(err)
	}
	Reset()
	got, err := ReadCachedStudios()
	if err != nil {
		t.Fatalf("ReadCachedStudios failed: %v", err)
	}
	if len(got) != len(expected) || got[1].Id != "studio-1" || got[1].Name != "Studio One" {
		t.Fatalf("unexpected cached studios: %#v", got)
	}
}

func BenchmarkReadStudioSnapshot100Projects(b *testing.B) {
	db, err := openCatalog(b.TempDir(), "account")
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("INSERT INTO studios (studio_key, studio_name, refreshed_at) VALUES ('studio', 'Studio', '2026-12-18T00:00:00Z')"); err != nil {
		b.Fatal(err)
	}
	remote := make([]repository.ProjectInfo, 100)
	for i := range remote {
		remote[i] = repository.ProjectInfo{Id: fmt.Sprintf("project-%d", i), Name: fmt.Sprintf("Project %d", i), HasRemote: true}
	}
	tx, err := db.Beginx()
	if err != nil {
		b.Fatal(err)
	}
	if _, err = reconcileRemoteProjects(tx, StudioRefresh{studioKey: "studio"}, StudioRefreshResult{Remote: remote, RemoteSuccess: true}); err != nil {
		tx.Rollback()
		b.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		snapshot, err := readStudioSnapshot(db, "studio", "Studio")
		if err != nil || len(snapshot.Projects) != len(remote) {
			b.Fatalf("invalid snapshot: %d, %v", len(snapshot.Projects), err)
		}
	}
}
