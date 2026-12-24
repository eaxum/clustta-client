package settings

import (
	"clustta/internal/auth_service"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestUserSettingsMigration(t *testing.T) {
	keyring.MockInit()
	auth_service.ResetAccountCache()
	t.Cleanup(func() {
		auth_service.ResetAccountCache()
		keyring.MockInit()
	})
	root := t.TempDir()
	path := filepath.Join(root, "account", "user.sqlite")
	legacy := filepath.Join(root, "account.json")
	data := []byte(`{
		"theme":"dark","show_type_icons":false,"use_grid":true,
		"working_dir":"legacy-folder","working_dir_bookmark":"AQID",
		"pinned_projects":{"Studio":["project"]},
		"pinned_project_entries":[{"id":"project","studio_name":"Studio","name":"Project"}],
		"workspaces":{"project":[{"name":"Test","viewMode":"invalid"}]},
		"code_editor_sessions":{"project":{"active_path":"script.py"}},
		"integration_credentials":{"provider":{"integration_id":"provider","access_token":"legacy-secret","api_url":"https://example.com"}}
	}`)
	if err := os.WriteFile(legacy, data, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := openUserSettings(path, legacy, "account")
	if err != nil {
		t.Fatal(err)
	}
	settings, err := readSettings(db, []string{keyTheme, keyShowTypeIcons, keyDefaultViewMode, keyDefaultLocationID, keyProjectLocations, keyWorkingDir, keyPinnedProjects, keyPinnedProjectEntries, keyWorkSpaces, keyCodeEditorSessions, keyIntegrationCreds})
	if err != nil {
		t.Fatal(err)
	}
	if settings.Theme != "dark" || settings.DefaultViewMode != viewModeGrid ||
		settings.ShowTypeIcons == nil || *settings.ShowTypeIcons ||
		settings.WorkingDir != "" || len(settings.ProjectLocations) != 1 {
		t.Fatalf("unexpected migrated preferences")
	}
	location := settings.ProjectLocations[0]
	if location.Path != "legacy-folder" || string(location.Bookmark) != string([]byte{1, 2, 3}) ||
		location.ID != settings.DefaultLocationID || !location.IsDefault {
		t.Fatal("location data was not preserved")
	}
	if len(settings.PinnedProjects["Studio"]) != 1 || len(settings.PinnedProjectEntries) != 1 ||
		settings.CodeEditorSessions["project"].ActivePath != "script.py" ||
		settings.WorkSpaces["project"][0].(map[string]interface{})["viewMode"] != viewModeList {
		t.Fatal("structured settings were not preserved")
	}
	var metadata string
	if err := db.Get(&metadata, "SELECT value_json FROM settings WHERE key = ?", keyIntegrationCreds); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(metadata, "legacy-secret") || settings.IntegrationCreds["provider"].ApiUrl != "https://example.com" {
		t.Fatal("integration metadata was not migrated securely")
	}
	access, _, err := loadIntegrationSecrets(integrationSecretKey("account", "provider"))
	if err != nil || access != "legacy-secret" {
		t.Fatal("legacy credential was not migrated")
	}
	if err := updateSettings(db, []string{keyTheme}, func(settings *Settings) error {
		settings.Theme = "light"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = openUserSettings(path, legacy, "account")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	settings, err = readSettings(db, []string{keyTheme})
	if err != nil || settings.Theme != "light" {
		t.Fatal("migration was repeated")
	}
	backup, err := os.ReadFile(legacy)
	if err != nil || string(backup) != string(data) {
		t.Fatal("original JSON was changed")
	}
}

func TestUserSettingsTransactionConcurrentUpdates(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "user.sqlite")
	legacy := filepath.Join(root, "account.json")
	first, err := openUserSettings(path, legacy, "account")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := openUserSettings(path, legacy, "account")
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	const updateCount = 20
	var writers sync.WaitGroup
	for i := range updateCount {
		db := first
		if i%2 == 1 {
			db = second
		}
		writers.Add(1)
		go func() {
			defer writers.Done()
			err := updateSettings(db, []string{keyPinnedProjects, keyTheme}, func(settings *Settings) error {
				if settings.PinnedProjects == nil {
					settings.PinnedProjects = make(map[string][]string)
				}
				settings.PinnedProjects["Studio"] = append(settings.PinnedProjects["Studio"], fmt.Sprint(i))
				settings.Theme = "dark"
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	writers.Wait()
	failure := errors.New("rejected update")
	err = updateSettings(second, []string{keyPinnedProjects, keyTheme}, func(settings *Settings) error {
		settings.PinnedProjects = nil
		settings.Theme = "light"
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("unexpected transaction error: %v", err)
	}
	settings, err := readSettings(first, []string{keyPinnedProjects, keyTheme})
	if err != nil || len(settings.PinnedProjects["Studio"]) != updateCount || settings.Theme != "dark" {
		t.Fatal("concurrent updates or rollback lost data")
	}
}

func TestUserSettingsMigrationRetry(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "user.sqlite")
	legacy := filepath.Join(root, "account.json")
	if err := os.WriteFile(legacy, []byte(`{"theme":"dark"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if db, err := openUserSettings(path, legacy, "account"); err == nil {
		db.Close()
		t.Fatal("invalid JSON was accepted")
	}
	if err := os.WriteFile(legacy, []byte(`{"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := openUserSettings(path, legacy, "account")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	settings, err := readSettings(db, []string{keyTheme})
	if err != nil || settings.Theme != "dark" {
		t.Fatal("migration could not be retried")
	}
}

func TestUserSettingsAccountSwitch(t *testing.T) {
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
	t.Cleanup(ResetUserSettings)

	first := auth_service.NewOfflineAccountToken()
	if err := auth_service.AddAccountToken(first); err != nil {
		t.Fatal(err)
	}
	if err := SetTheme("dark"); err != nil {
		t.Fatal(err)
	}
	if err := SaveIntegrationCredential(IntegrationCredential{IntegrationId: "provider", AccessToken: "first"}); err != nil {
		t.Fatal(err)
	}
	second := first
	second.User.Id = "second-account"
	second.AuthMode = auth_service.AuthModeGlobal
	if err := auth_service.AddAccountToken(second); err != nil {
		t.Fatal(err)
	}
	if err := SetTheme("light"); err != nil {
		t.Fatal(err)
	}
	if _, err := GetIntegrationCredential("provider"); err == nil {
		t.Fatal("credentials leaked across accounts")
	}
	if err := auth_service.SwitchToAccount(first.User.Id); err != nil {
		t.Fatal(err)
	}
	theme, err := GetTheme()
	if err != nil || theme != "dark" {
		t.Fatal("account preference was not preserved")
	}
	cred, err := GetIntegrationCredential("provider")
	if err != nil || cred.AccessToken != "first" {
		t.Fatal("account credentials were not preserved")
	}
}
func TestUserSettingsKeyringMigrationRetry(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "user.sqlite")
	legacy := filepath.Join(root, "account.json")
	data := []byte(`{"integration_credentials":{"provider":{"integration_id":"provider","access_token":"secret"}}}`)
	if err := os.WriteFile(legacy, data, 0o600); err != nil {
		t.Fatal(err)
	}
	keyring.MockInitWithError(errors.New("keyring locked"))
	auth_service.ResetAccountCache()
	t.Cleanup(func() {
		auth_service.ResetAccountCache()
		keyring.MockInit()
	})
	if db, err := openUserSettings(path, legacy, "account"); err == nil {
		db.Close()
		t.Fatal("migration succeeded with an unavailable keyring")
	}
	keyring.MockInit()
	db, err := openUserSettings(path, legacy, "account")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	access, _, err := loadIntegrationSecrets(integrationSecretKey("account", "provider"))
	if err != nil || access != "secret" {
		t.Fatal("credential migration could not be retried")
	}
	backup, err := os.ReadFile(legacy)
	if err != nil || string(backup) != string(data) {
		t.Fatal("migration modified legacy JSON")
	}
}

func TestGetStartupPreferencesDefaultsAndPersistedValues(t *testing.T) {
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
	t.Cleanup(ResetUserSettings)

	if err := auth_service.AddAccountToken(auth_service.NewOfflineAccountToken()); err != nil {
		t.Fatal(err)
	}
	defaults, err := GetStartupPreferences()
	if err != nil {
		t.Fatalf("GetStartupPreferences defaults failed: %v", err)
	}
	if defaults.Theme != "dark" || defaults.CornerStyle != defaultCornerStyle || defaults.IconScheme != "solid" || defaults.StartupView != StartupViewDashboard || !defaults.ShowUntracked {
		t.Fatalf("unexpected defaults: %#v", defaults)
	}

	if err := SetTheme("light"); err != nil {
		t.Fatal(err)
	}
	if err := SetCornerStyle(cornerStyleSquare); err != nil {
		t.Fatal(err)
	}
	if err := SetCornerStyle("invalid"); err == nil {
		t.Fatal("expected error for invalid corner style")
	}
	cornerStyle, err := GetCornerStyle()
	if err != nil {
		t.Fatal(err)
	}
	if cornerStyle != cornerStyleSquare {
		t.Fatalf("expected corner style %q, got %q", cornerStyleSquare, cornerStyle)
	}
	if err := SetLastStudio("MyStudio"); err != nil {
		t.Fatal(err)
	}
	if err := SetStartupView(StartupViewRecentStudio); err != nil {
		t.Fatal(err)
	}
	if err := SetShowTypeIcons(false); err != nil {
		t.Fatal(err)
	}
	if err := SetProjectDirectory(root); err != nil {
		t.Fatal(err)
	}

	got, err := GetStartupPreferences()
	if err != nil {
		t.Fatalf("GetStartupPreferences persisted failed: %v", err)
	}
	if got.Theme != "light" || got.CornerStyle != cornerStyleSquare || got.LastStudio != "MyStudio" || got.StartupView != StartupViewRecentStudio || got.ShowTypeIcons || got.ProjectDirectory != root {
		t.Fatalf("unexpected persisted preferences: %#v", got)
	}
}
