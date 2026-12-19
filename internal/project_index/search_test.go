package projectindex

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"clustta/internal/auth_service"
	"clustta/internal/repository"
	"clustta/internal/settings"
	"clustta/internal/utils"

	"github.com/jmoiron/sqlx"
)

func createSearchFixture(t testing.TB, path, id, studio, account string) {
	t.Helper()
	db, err := sqlx.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(repository.ProjectSchema); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO role (id, mtime, name, view_asset) VALUES ('search-role', 1, 'artist', 1);
		INSERT INTO user (id, mtime, added_at, first_name, last_name, username, email, role_id)
			VALUES (?, 1, 1, 'Search', 'User', 'search', 'search@local', 'search-role');
		INSERT INTO config (name, value, mtime) VALUES
			('project_id', ?, 1), ('project_name', 'Scene project', 1), ('studio_name', ?, 1), ('working_dir', ?, 1);
		INSERT INTO collection (id, created_at, mtime, name, collection_type_id, parent_id)
			VALUES ('visible-folder', CURRENT_TIMESTAMP, 1, 'Scene collection', 'generic', ''),
			('private-folder', CURRENT_TIMESTAMP, 1, 'Private scene', 'generic', '');
		INSERT INTO asset (id, created_at, mtime, name, extension, status_id, asset_type_id, collection_id, assignee_id, trashed)
			VALUES ('visible', CURRENT_TIMESTAMP, 1, 'Scene', '.blend', 'todo', 'generic', 'visible-folder', ?, 0),
			('private', CURRENT_TIMESTAMP, 1, 'Scene private', '.blend', 'todo', 'generic', 'private-folder', '', 0),
			('trashed', CURRENT_TIMESTAMP, 1, 'Scene deleted', '.blend', 'todo', 'generic', '', '', 1),
			('literal', CURRENT_TIMESTAMP, 1, '100%_done', '.txt', 'todo', 'generic', '', '', 0),
			('unicode', CURRENT_TIMESTAMP, 1, 'Éclairage', '.blend', 'todo', 'generic', '', '', 0);
	`, account, id, studio, filepath.Dir(path), account); err != nil {
		t.Fatal(err)
	}
}

func TestPowerSearchSessionVisibilityAndLifecycle(t *testing.T) {
	account := activateCatalogTestAccount(t)
	root := t.TempDir()
	if err := settings.SetProjectDirectory(root); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "personal.clst")
	createSearchFixture(t, path, "personal-project", "Personal", account)
	request := SearchRequest{SessionID: "test", Query: "scene", IncludeProjects: true}
	page, err := Search(context.Background(), request)
	if err != nil || page.Incomplete || len(page.Results) != 5 || page.Results[0].ID != "visible" {
		t.Fatalf("unexpected initial search: %+v, %v", page, err)
	}
	connection := searchState.session.connections[pathKey(path)].db
	if connection == nil {
		t.Fatal("search did not retain a source connection")
	}
	releaseUnrelated := BeginSearchDirectoryMutation(t.TempDir())
	releaseUnrelated()
	if searchState.session.connections[pathKey(path)].db != connection || !discoveryState.complete {
		t.Fatal("an unrelated directory mutation interrupted power search")
	}

	request.Query = "%_"
	page, err = Search(context.Background(), request)
	if err != nil || len(page.Results) != 1 || page.Results[0].ID != "literal" {
		t.Fatalf("literal wildcard query was incorrect: %+v, %v", page, err)
	}
	if searchState.session.connections[pathKey(path)].db != connection {
		t.Fatal("subsequent query did not reuse the connection")
	}
	request.Query = "ÉCLAIR"
	page, err = Search(context.Background(), request)
	if err != nil || len(page.Results) != 1 || page.Results[0].ID != "unicode" {
		t.Fatalf("Unicode match failed: %+v, %v", page, err)
	}

	writer, err := sqlx.Connect("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Exec("UPDATE role SET view_asset = 0; UPDATE asset SET name = 'Scene updated' WHERE id = 'visible'"); err != nil {
		writer.Close()
		t.Fatal(err)
	}
	defer writer.Close()

	request.Query = "scene"
	request.IncludeProjects = false
	page, err = Search(context.Background(), request)
	if err != nil || page.Incomplete || len(page.Results) != 2 {
		t.Fatalf("restricted query returned wrong results: %+v, %v", page, err)
	}
	for _, result := range page.Results {
		if result.ID != "visible" && result.ID != "visible-folder" {
			t.Fatalf("restricted item leaked: %+v", result)
		}
	}
	if searchState.session.connections[pathKey(path)].db != connection {
		t.Fatal("WAL edits replaced a reusable source connection")
	}
	writer.Close()

	release := BeginSearchSourceMutation(path)
	if _, exists := searchState.session.connections[pathKey(path)]; exists {
		t.Fatal("source mutation did not close the affected connection")
	}
	if err := utils.CheckpointProjectWAL(path); err != nil {
		release()
		t.Fatal(err)
	}
	if err := os.Rename(path, filepath.Join(root, "moved.clst")); err != nil {
		release()
		t.Fatal(err)
	}
	release()
	ClosePowerSearch(request.SessionID)

	request.Query = "scene"
	page, err = Search(context.Background(), request)
	if err != nil || len(page.Results) != 2 || page.Results[0].ProjectURI != filepath.Join(root, "moved.clst") {
		t.Fatalf("renamed source not discovered: %+v, %v", page, err)
	}
	searchState.Lock()
	searchState.session.timer.Reset(time.Millisecond)
	searchState.Unlock()
	deadline := time.Now().Add(time.Second)
	for {
		searchState.Lock()
		closed := searchState.session == nil
		searchState.Unlock()
		if closed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("idle search session did not close")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestPowerSearchStudioScopeAndRevocation(t *testing.T) {
	account := activateCatalogTestAccount(t)
	root := t.TempDir()
	if err := settings.SetProjectDirectory(root); err != nil {
		t.Fatal(err)
	}
	createSearchFixture(t, filepath.Join(root, "personal.clst"), "personal", "Personal", account)
	createSearchFixture(t, filepath.Join(root, "studio.clst"), "studio-project", "Studio", account)
	if err := EnsureLocalProjects(); err != nil {
		t.Fatal(err)
	}
	refresh, _, err := BeginStudioRefresh(account, "studio-id", "Studio")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := FinishStudioRefresh(refresh, StudioRefreshResult{RemoteSuccess: true, Remote: []repository.ProjectInfo{{Id: "studio-project"}}}); err != nil {
		t.Fatal(err)
	}

	request := SearchRequest{SessionID: "scope", StudioID: "studio-id", StudioName: "Studio", Query: "scene"}
	page, err := Search(context.Background(), request)
	if err != nil || len(page.Results) != 4 {
		t.Fatalf("studio scope returned wrong matches: %+v, %v", page, err)
	}
	for _, result := range page.Results {
		if result.ProjectID != "studio-project" {
			t.Fatalf("studio scope leaked another project: %+v", result)
		}
	}
	request.StudioID, request.StudioName = "", ""
	page, err = Search(context.Background(), request)
	if err != nil || len(page.Results) != 8 {
		t.Fatalf("dashboard scope returned wrong matches: %+v, %v", page, err)
	}

	personalPath := filepath.Join(root, "personal.clst")
	personalConnection := searchState.session.connections[pathKey(personalPath)].db
	if personalConnection == nil {
		t.Fatal("dashboard did not retain the Personal project connection")
	}
	studioPath := filepath.Join(root, "studio.clst")
	releaseStudio := BeginSearchSourceMutation(studioPath)
	if _, exists := searchState.session.connections[pathKey(studioPath)]; exists ||
		searchState.session.connections[pathKey(personalPath)].db != personalConnection {
		releaseStudio()
		t.Fatal("source mutation did not preserve unrelated connections")
	}
	releaseStudio()

	refresh, _, err = BeginStudioRefresh(account, "studio-id", "Studio")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := FinishStudioRefresh(refresh, StudioRefreshResult{RemoteSuccess: true}); err != nil {
		t.Fatal(err)
	}
	if searchState.session == nil {
		t.Fatal("revocation discarded unrelated search connections")
	}
	page, err = Search(context.Background(), request)
	if err != nil || len(page.Results) != 4 {
		t.Fatalf("revoked project remained searchable: %+v, %v", page, err)
	}
	if searchState.session.connections[pathKey(personalPath)].db != personalConnection {
		t.Fatal("remote revocation unnecessarily reopened Personal project")
	}

	for _, result := range page.Results {
		if result.ProjectID != "personal" {
			t.Fatalf("revoked project leaked: %+v", result)
		}
	}
	other := auth_service.NewOfflineAccountToken()
	other.User.Id = "another-account"
	other.AuthMode = auth_service.AuthModeGlobal
	if err := auth_service.AddAccountToken(other); err != nil {
		t.Fatal(err)
	}
	Reset()
	page, err = Search(context.Background(), request)
	if err != nil || len(page.Results) != 0 {
		t.Fatalf("account switch leaked results: %+v, %v", page, err)
	}
}

func TestPowerSearchPaginationAndCancellation(t *testing.T) {
	account := activateCatalogTestAccount(t)
	root := t.TempDir()
	if err := settings.SetProjectDirectory(root); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "pages.clst")
	createSearchFixture(t, path, "pages", "Personal", account)
	db, err := sqlx.Connect("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`WITH RECURSIVE numbers(value) AS (SELECT 1 UNION ALL SELECT value+1 FROM numbers WHERE value<75)
		INSERT INTO asset (id, created_at, mtime, name, extension, status_id, asset_type_id)
		SELECT printf('page-%03d', value), CURRENT_TIMESTAMP, 1, CASE WHEN value%2=0 THEN printf('PAGE-%03d', value) ELSE printf('page-%03d', value) END, '.txt', 'todo', 'generic' FROM numbers`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	request := SearchRequest{SessionID: "pages", Query: "page"}
	first, err := Search(context.Background(), request)
	if err != nil || len(first.Results) != 50 || !first.HasMore {
		t.Fatalf("unexpected first page: %d, %v, %v", len(first.Results), first.HasMore, err)
	}
	request.Offset = len(first.Results)
	second, err := Search(context.Background(), request)
	if err != nil || len(second.Results) != 25 || second.HasMore || second.Results[0].ID != "page-027" {
		t.Fatalf("unexpected second page: %d, %v, %v", len(second.Results), second.HasMore, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Search(ctx, request); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled request was not rejected: %v", err)
	}
	ClosePowerSearch(request.SessionID)
	if searchState.session != nil {
		t.Fatal("closing search left source handles open")
	}
}

func BenchmarkPowerSearchRestricted(b *testing.B) {
	root := b.TempDir()
	path := filepath.Join(root, "restricted.clst")
	createSearchFixture(b, path, "restricted", "Personal", "account")
	db, err := sqlx.Connect("sqlite3", path)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE role SET view_asset = 0;
		WITH RECURSIVE numbers(value) AS (SELECT 1 UNION ALL SELECT value+1 FROM numbers WHERE value<1000)
		INSERT INTO asset (id, created_at, mtime, name, extension, status_id, asset_type_id, assignee_id, collection_id)
		SELECT printf('bench-%04d', value), CURRENT_TIMESTAMP, 1, printf('Scene-%04d', value), '.blend', 'todo', 'generic',
			CASE WHEN value%10=0 THEN 'account' ELSE '' END, 'visible-folder' FROM numbers`); err != nil {
		db.Close()
		b.Fatal(err)
	}
	db.Close()
	source := searchSource{ProjectID: "restricted", StudioName: "Personal", DatabasePath: path}
	reader, err := utils.OpenDbReadOnly(path)
	if err != nil {
		b.Fatal(err)
	}
	defer reader.Close()
	b.ResetTimer()
	for range b.N {
		matches, err := searchProject(context.Background(), reader, source, "account", false, "scene", searchPageLimit)
		if err != nil || len(matches) != searchPageLimit {
			b.Fatalf("restricted source search failed: %v", err)
		}
	}
}
