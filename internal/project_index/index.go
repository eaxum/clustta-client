package projectindex

import (
	"database/sql"
	"errors"
	"log"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"clustta/internal/auth_service"
	"clustta/internal/settings"

	"github.com/jmoiron/sqlx"
)

const indexVersion = 1

type Entry struct {
	ProjectID        string `json:"project_id" db:"project_id"`
	ProjectName      string `json:"project_name" db:"project_name"`
	StudioName       string `json:"studio_name" db:"studio_name"`
	DatabasePath     string `json:"database_path" db:"database_path"`
	WorkingDirectory string `json:"working_directory" db:"working_directory"`
	UpdatedAt        string `json:"updated_at" db:"updated_at"`
}

var indexState struct {
	sync.Mutex
	accountID string
	database  *sqlx.DB
}

var activationGeneration atomic.Uint64

func Resolve(filePath string) (Entry, bool, error) {
	entry, _, found, err := ResolveCanonical(filePath)
	return entry, found, err
}

func ResolveCanonical(filePath string) (Entry, string, bool, error) {
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return Entry{}, "", false, err
	}
	return ResolveCanonicalForAccount(user.Id, filePath)
}

func ResolveCanonicalForAccount(accountID, filePath string) (Entry, string, bool, error) {
	generation := activationGeneration.Load()
	canonicalFile, err := canonicalPath(filePath)
	if err != nil {
		return Entry{}, "", false, err
	}
	var entry Entry
	var found bool
	err = withAccountIndex(accountID, generation, func(db *sqlx.DB) error {
		var resolveErr error
		entry, found, resolveErr = resolveEntry(db, canonicalFile)
		return resolveErr
	})
	return entry, canonicalFile, found, err
}

func Upsert(entry Entry) error {
	return UpsertMany([]Entry{entry})
}

func UpsertMany(entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}
	return UpsertManyForAccount(user.Id, entries)
}

// UpsertManyForAccount indexes source metadata for the account that read it.
func UpsertManyForAccount(accountID string, entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}
	generation := activationGeneration.Load()
	prepared := make([]indexedEntry, 0, len(entries))
	for _, entry := range entries {
		canonicalEntry, err := prepareEntry(entry)
		if err != nil {
			return err
		}
		prepared = append(prepared, indexedEntry{Entry: canonicalEntry})
	}
	return withAccountIndex(accountID, generation, func(db *sqlx.DB) error {
		return upsertEntries(db, prepared)
	})
}

func RemoveProject(projectID string) error {
	if strings.TrimSpace(projectID) == "" {
		return nil
	}
	return withActiveIndex(func(db *sqlx.DB) error {
		_, err := db.Exec("DELETE FROM local_projects WHERE project_id = ?", projectID)
		return err
	})
}

func RemoveDatabasePath(databasePath string) error {
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}
	return RemoveDatabasePathForAccount(user.Id, databasePath)
}

func RemoveDatabasePathForAccount(accountID, databasePath string) error {
	canonical, err := canonicalPath(databasePath)
	if err != nil {
		return err
	}
	return withAccountIndex(accountID, activationGeneration.Load(), func(db *sqlx.DB) error {
		_, err := db.Exec("DELETE FROM local_projects WHERE database_key = ?", pathKey(canonical))
		return err
	})
}

func Reset() {
	activationGeneration.Add(1)
	ClosePowerSearch("")
	indexState.Lock()
	closeIndexLocked()
	indexState.Unlock()
	settings.ResetUserSettings()
}

func closeIndexLocked() {
	if indexState.database != nil {
		if err := indexState.database.Close(); err != nil {
			log.Printf("Failed to close project catalog: %v", err)
		}
	}
	indexState.database = nil
	indexState.accountID = ""
}

func withActiveIndex(operation func(*sqlx.DB) error) error {
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}
	return withAccountIndex(user.Id, activationGeneration.Load(), operation)
}

func withAccountIndex(accountID string, generation uint64, operation func(*sqlx.DB) error) error {
	indexState.Lock()
	defer indexState.Unlock()
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}
	if user.Id != accountID || activationGeneration.Load() != generation {
		return errors.New("active account changed during project indexing")
	}
	if indexState.database == nil || indexState.accountID != accountID {
		closeIndexLocked()
		root, err := settings.GetRoamingPath()
		if err != nil {
			return err
		}
		database, err := openCatalog(filepath.Join(root, "Clustta"), accountID)
		if err != nil {
			return err
		}
		indexState.database = database
		indexState.accountID = accountID
	}
	if activationGeneration.Load() != generation {
		return errors.New("active account changed during project indexing")
	}
	return operation(indexState.database)
}

func prepareEntry(entry Entry) (Entry, error) {
	if strings.TrimSpace(entry.ProjectID) == "" || strings.TrimSpace(entry.DatabasePath) == "" {
		return Entry{}, errors.New("project index entry is incomplete")
	}
	databasePath, err := canonicalPath(entry.DatabasePath)
	if err != nil {
		return Entry{}, err
	}
	workingDirectory := ""
	if strings.TrimSpace(entry.WorkingDirectory) != "" {
		workingDirectory, err = canonicalPath(entry.WorkingDirectory)
		if err != nil {
			return Entry{}, err
		}
	}
	entry.DatabasePath = databasePath
	entry.WorkingDirectory = workingDirectory
	entry.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	return entry, nil
}

func resolveEntry(db *sqlx.DB, canonicalFile string) (Entry, bool, error) {
	ancestors := []string{}
	for directory := canonicalFile; ; directory = filepath.Dir(directory) {
		ancestors = append(ancestors, pathKey(directory))
		if filepath.Dir(directory) == directory {
			break
		}
	}
	query, args, err := sqlx.In("SELECT project_id, project_name, studio_name, database_path, working_directory, updated_at FROM local_projects WHERE working_directory_key IN (?) ORDER BY length(working_directory_key) DESC, updated_at DESC, database_key LIMIT 1", ancestors)
	if err != nil {
		return Entry{}, false, err
	}
	var entry Entry
	err = db.Get(&entry, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, false, nil
	}
	return entry, err == nil, err
}

func canonicalPath(path string) (string, error) {
	absolute, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err == nil {
		return resolved, nil
	}
	return absolute, nil
}

func pathKey(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}
