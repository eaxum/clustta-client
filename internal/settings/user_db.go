package settings

import (
	"clustta/internal/appdb"
	"clustta/internal/auth_service"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

const (
	userSettingsSchemaVersion = 1
	userSettingsFilename      = "user.sqlite"
)

var userSettingsState struct {
	sync.Mutex
	path string
	db   *sqlx.DB
}

func ResetUserSettings() {
	userSettingsState.Lock()
	defer userSettingsState.Unlock()
	closeUserSettings()
}

func closeUserSettings() {
	if userSettingsState.db != nil {
		if err := userSettingsState.db.Close(); err != nil {
			log.Printf("Failed to close user settings: %v", err)
		}
	}
	userSettingsState.db = nil
	userSettingsState.path = ""
}

func withUserSettingsDB(operation func(*sqlx.DB, string) error) error {
	userSettingsState.Lock()
	defer userSettingsState.Unlock()

	user, err := auth_service.GetActiveUser()
	if err != nil {
		closeUserSettings()
		return err
	}
	root, err := GetRoamingPath()
	if err != nil {
		return err
	}
	root = filepath.Join(root, "Clustta")
	path := filepath.Join(root, user.Id, userSettingsFilename)
	if userSettingsState.path != path {
		closeUserSettings()
		db, err := openUserSettings(path, filepath.Join(root, user.Id+".json"), user.Id)
		if err != nil {
			return err
		}
		userSettingsState.db = db
		userSettingsState.path = path
	}
	return operation(userSettingsState.db, user.Id)
}

// openUserSettings imports legacy settings exactly once, under an immediate transaction.
func openUserSettings(path, legacyPath, accountID string) (*sqlx.DB, error) {
	db, err := appdb.OpenDurable(path)
	if err != nil {
		return nil, err
	}
	if err := migrateUserSettings(db, legacyPath, accountID); err != nil {
		db.Close()
		return nil, fmt.Errorf("initialize user settings: %w", err)
	}
	return db, nil
}

func migrateUserSettings(db *sqlx.DB, legacyPath, accountID string) error {
	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var version int
	if err := tx.Get(&version, "PRAGMA user_version"); err != nil {
		return err
	}
	if version == userSettingsSchemaVersion {
		return tx.Commit()
	}
	if version != 0 {
		return fmt.Errorf("unsupported user settings version %d", version)
	}
	if _, err := tx.Exec("CREATE TABLE settings (key TEXT PRIMARY KEY, value_json TEXT NOT NULL)"); err != nil {
		return err
	}

	settings := Settings{}
	var legacy struct {
		UseGrid *bool `json:"use_grid"`
	}
	data, err := os.ReadFile(legacyPath)
	if err == nil {
		if err := json.Unmarshal(data, &settings); err != nil {
			return err
		}
		if err := json.Unmarshal(data, &legacy); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	migrateViewModes(&settings, legacy.UseGrid)
	migrateWorkingDirectory(&settings)
	migrateLocationIDsToUUID(&settings)
	if err := migrateIntegrationCredentials(accountID, settings.IntegrationCreds); err != nil {
		return err
	}
	values, err := encodeSettings(settings)
	if err != nil {
		return err
	}
	for key, value := range values {
		if err := writeSetting(tx, key, value); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", userSettingsSchemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

func migrateWorkingDirectory(settings *Settings) {
	if len(settings.ProjectLocations) != 0 || settings.WorkingDir == "" {
		return
	}
	location := ProjectLocation{
		ID: uuid.NewString(), Name: "Default", Path: settings.WorkingDir,
		IsDefault: true, ProjectIDs: []string{}, Bookmark: settings.WorkingDirBookmark,
	}
	if runtime.GOOS == "darwin" && len(location.Bookmark) == 0 {
		bookmark, err := CreateBookmarkFromPath(location.Path)
		if err != nil {
			log.Printf("Failed to create bookmark during migration: %v", err)
		}
		location.Bookmark = bookmark
	}
	settings.ProjectLocations = []ProjectLocation{location}
	settings.DefaultLocationID = location.ID
	settings.WorkingDir = ""
	settings.WorkingDirBookmark = nil
}

func encodeSettings(settings Settings) (map[string]json.RawMessage, error) {
	data, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	var values map[string]json.RawMessage
	err = json.Unmarshal(data, &values)
	return values, err
}

func readSettings(db sqlx.Queryer, keys []string) (Settings, error) {
	var settings Settings
	query, args, err := sqlx.In("SELECT key, value_json FROM settings WHERE key IN (?)", keys)
	if err != nil {
		return settings, err
	}
	rows, err := db.Queryx(query, args...)
	if err != nil {
		return settings, err
	}
	defer rows.Close()

	values := make(map[string]json.RawMessage, len(keys))
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return settings, err
		}
		values[key] = json.RawMessage(value)
	}
	if err := rows.Err(); err != nil {
		return settings, err
	}
	data, err := json.Marshal(values)
	if err != nil {
		return settings, err
	}
	err = json.Unmarshal(data, &settings)
	return settings, err
}

func writeSetting(tx *sqlx.Tx, key string, value json.RawMessage) error {
	if value == nil {
		_, err := tx.Exec("DELETE FROM settings WHERE key = ?", key)
		return err
	}
	_, err := tx.Exec(`INSERT INTO settings (key, value_json) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json WHERE settings.value_json <> excluded.value_json`, key, string(value))
	return err
}

func loadUserSettings(keys ...string) (Settings, error) {
	var result Settings
	err := withUserSettingsDB(func(db *sqlx.DB, _ string) error {
		var err error
		result, err = readSettings(db, keys)
		return err
	})
	return result, err
}

func updateSettings(db *sqlx.DB, keys []string, update func(*Settings) error) error {
	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	settings, err := readSettings(tx, keys)
	if err != nil {
		return err
	}
	if err := update(&settings); err != nil {
		return err
	}
	if len(settings.WorkSpaces) > 0 {
		migrateViewModes(&settings, nil)
	}
	values, err := encodeSettings(settings)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err := writeSetting(tx, key, values[key]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func updateUserSettings(keys []string, update func(*Settings) error) error {
	return withUserSettingsDB(func(db *sqlx.DB, _ string) error {
		return updateSettings(db, keys, update)
	})
}

func updateUserSettingsValue[T any](keys []string, empty T, update func(*Settings) (T, error)) (T, error) {
	var result T
	err := updateUserSettings(keys, func(settings *Settings) error {
		var err error
		result, err = update(settings)
		return err
	})
	if err != nil {
		return empty, err
	}
	return result, nil
}
