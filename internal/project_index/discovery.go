package projectindex

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"clustta/internal/auth_service"
	"clustta/internal/settings"
	"clustta/internal/utils"

	"github.com/jmoiron/sqlx"
)

var discoveryState struct {
	sync.Mutex
	accountID  string
	generation uint64
	complete   bool
}

var errProjectNotVisible = errors.New("project is not visible to the active account")

func EnsureLocalProjects() error {
	discoveryState.Lock()
	defer discoveryState.Unlock()
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}
	generation := activationGeneration.Load()
	if discoveryState.complete && discoveryState.accountID == user.Id && discoveryState.generation == generation {
		return nil
	}

	paths, roots, err := localProjectFiles()
	if err != nil {
		return err
	}
	var stored []indexedEntry
	err = withAccountIndex(user.Id, generation, func(db *sqlx.DB) error {
		return db.Select(&stored, "SELECT project_id, project_name, studio_name, database_path, working_directory, updated_at, source_fingerprint FROM local_projects")
	})
	if err != nil {
		return err
	}
	existing := make(map[string]indexedEntry, len(stored))
	for _, entry := range stored {
		existing[pathKey(entry.DatabasePath)] = entry
	}

	entries := make([]indexedEntry, 0, len(paths))
	removed := []string{}
	seen := map[string]bool{}
	for _, path := range paths {
		canonical, err := canonicalPath(path)
		if err != nil {
			return err
		}
		if !withinRoots(canonical, roots) {
			continue
		}
		key := pathKey(canonical)
		seen[key] = true
		if isSearchSourceMutating(canonical) {
			continue
		}
		fingerprint, err := sourceFingerprint(canonical)
		if err != nil {
			log.Printf("Failed to fingerprint local project %s: %v", path, err)
			continue
		}
		if previous, ok := existing[key]; ok && previous.Fingerprint == fingerprint {
			continue
		}
		entry, err := inspectProject(canonical, user.Id)
		if errors.Is(err, errProjectNotVisible) {
			removed = append(removed, key)
			continue
		}
		if err != nil {
			log.Printf("Failed to inspect local project %s: %v", path, err)
			continue
		}
		entries = append(entries, entry)
	}

	for _, entry := range stored {
		key := pathKey(entry.DatabasePath)
		if seen[key] || !withinRoots(entry.DatabasePath, roots) {
			continue
		}
		if _, err := os.Stat(entry.DatabasePath); os.IsNotExist(err) {
			removed = append(removed, key)
		}
	}
	err = withAccountIndex(user.Id, generation, func(db *sqlx.DB) error {
		return reconcileEntries(db, entries, removed, existing)
	})
	if err != nil {
		return err
	}
	discoveryState.accountID = user.Id
	discoveryState.generation = generation
	discoveryState.complete = true
	return nil
}

func reconcileEntries(db *sqlx.DB, entries []indexedEntry, removed []string, observed map[string]indexedEntry) error {
	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, entry := range entries {
		key := pathKey(entry.DatabasePath)
		unchanged, err := catalogEntryUnchanged(tx, key, observed)
		if err != nil {
			return err
		}
		fingerprint, err := sourceFingerprint(entry.DatabasePath)
		if err != nil || !unchanged || fingerprint != entry.Fingerprint {
			continue
		}
		if err = writeEntries(tx, []indexedEntry{entry}); err != nil {
			return err
		}
	}
	for _, key := range removed {
		unchanged, err := catalogEntryUnchanged(tx, key, observed)
		if err != nil {
			return err
		}
		if !unchanged {
			continue
		}
		if _, err = tx.Exec("DELETE FROM local_projects WHERE database_key = ?", key); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func catalogEntryUnchanged(tx *sqlx.Tx, key string, observed map[string]indexedEntry) (bool, error) {
	var count int
	previous, found := observed[key]
	if found {
		err := tx.Get(&count, "SELECT COUNT(*) FROM local_projects WHERE database_key = ? AND updated_at = ?", key, previous.UpdatedAt)
		return count == 1, err
	}
	err := tx.Get(&count, "SELECT COUNT(*) FROM local_projects WHERE database_key = ?", key)
	return count == 0, err
}

func localProjectFiles() ([]string, []string, error) {
	personalDirectory, err := settings.GetProjectDirectory()
	if err != nil {
		return nil, nil, err
	}
	sharedDirectory, err := settings.GetSharedProjectDirectory()
	if err != nil {
		return nil, nil, err
	}

	files := []string{}
	roots := []string{}
	for _, root := range []string{personalDirectory, sharedDirectory} {
		if strings.TrimSpace(root) == "" {
			continue
		}
		root, err = canonicalPath(root)
		if err != nil {
			return nil, nil, err
		}
		if _, err = os.Stat(root); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return nil, nil, err
		}
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".clst") {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
		roots = append(roots, root)
	}
	return files, roots, nil
}

func withinRoots(path string, roots []string) bool {
	for _, root := range roots {
		relative, err := filepath.Rel(root, path)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func sourceFingerprint(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("project path is not a regular file: %s", path)
	}
	wal, err := os.Stat(path + "-wal")
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	fingerprint := fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
	if wal != nil && wal.Size() > 0 {
		fingerprint += fmt.Sprintf(":%d:%d", wal.Size(), wal.ModTime().UnixNano())
	}
	return fingerprint, nil
}

func inspectProject(databasePath, accountID string) (indexedEntry, error) {
	if strings.TrimSpace(databasePath) == "" || !strings.EqualFold(filepath.Ext(databasePath), ".clst") {
		return indexedEntry{}, errors.New("invalid project database path")
	}
	canonical, err := canonicalPath(databasePath)
	if err != nil {
		return indexedEntry{}, err
	}
	before, err := sourceFingerprint(canonical)
	if err != nil {
		return indexedEntry{}, err
	}
	database, err := utils.OpenDbReadOnly(canonical)
	if err != nil {
		return indexedEntry{}, err
	}
	defer database.Close()
	transaction, err := database.Beginx()
	if err != nil {
		return indexedEntry{}, err
	}
	defer transaction.Rollback()

	var visible bool
	if err = transaction.Get(&visible, "SELECT EXISTS(SELECT 1 FROM user WHERE id = ?)", accountID); err != nil {
		return indexedEntry{}, err
	}
	if !visible {
		return indexedEntry{}, errProjectNotVisible
	}
	projectID, err := utils.GetProjectId(transaction)
	if err != nil {
		return indexedEntry{}, err
	}
	projectName, err := utils.GetProjectName(transaction)
	if err != nil {
		return indexedEntry{}, err
	}
	studioName, err := utils.GetStudioName(transaction)
	if err != nil {
		studioName = "Personal"
	}
	workingDirectory, err := utils.GetProjectWorkingDir(transaction)
	if err != nil {
		return indexedEntry{}, err
	}
	entry, err := prepareEntry(Entry{
		ProjectID:        projectID,
		ProjectName:      projectName,
		StudioName:       studioName,
		DatabasePath:     canonical,
		WorkingDirectory: workingDirectory,
	})
	if err != nil {
		return indexedEntry{}, err
	}
	if err = transaction.Commit(); err != nil {
		return indexedEntry{}, err
	}
	after, err := sourceFingerprint(canonical)
	if err != nil {
		return indexedEntry{}, err
	}
	if before != after {
		after = ""
	}
	return indexedEntry{Entry: entry, Fingerprint: after}, nil
}

// VerifyLocalProject validates the source identity and account membership.
func VerifyLocalProject(databasePath, accountID, projectID string) (bool, error) {
	db, err := utils.OpenDbReadOnly(databasePath)
	if err != nil {
		return false, err
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var member bool
	if err = tx.Get(&member, "SELECT EXISTS(SELECT 1 FROM user WHERE id = ?)", accountID); err != nil || !member {
		return false, err
	}
	id, err := utils.GetProjectId(tx)
	return err == nil && id == projectID, err
}
