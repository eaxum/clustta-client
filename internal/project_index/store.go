package projectindex

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"clustta/internal/appdb"

	"github.com/jmoiron/sqlx"
)

const catalogVersion = 2

const catalogSchema = `
CREATE TABLE IF NOT EXISTS local_projects (
    database_key TEXT PRIMARY KEY,
    database_path TEXT NOT NULL,
    project_id TEXT NOT NULL,
    project_name TEXT NOT NULL,
    studio_name TEXT NOT NULL,
    working_directory TEXT NOT NULL,
    working_directory_key TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    source_fingerprint TEXT NOT NULL DEFAULT '',
    studio_key TEXT NOT NULL DEFAULT '',
    listing_info TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS local_projects_working_directory ON local_projects(working_directory_key);
CREATE INDEX IF NOT EXISTS local_projects_project_id ON local_projects(project_id);
CREATE INDEX IF NOT EXISTS local_projects_studio ON local_projects(studio_key, studio_name);
CREATE TABLE IF NOT EXISTS studios (
    studio_key TEXT PRIMARY KEY,
    studio_name TEXT NOT NULL,
    refresh_generation INTEGER NOT NULL DEFAULT 0,
    refreshed_at TEXT NOT NULL DEFAULT '',
    attempted_at TEXT NOT NULL DEFAULT '',
    local_available BOOLEAN NOT NULL DEFAULT 0,
    refresh_error TEXT NOT NULL DEFAULT '',
    revoked BOOLEAN NOT NULL DEFAULT 0,
    metadata TEXT NOT NULL DEFAULT '',
    directory_refreshed_at TEXT NOT NULL DEFAULT '',
    directory_attempted_at TEXT NOT NULL DEFAULT '',
    directory_position INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS projects (
    studio_key TEXT NOT NULL REFERENCES studios(studio_key) ON DELETE CASCADE,
    project_id TEXT NOT NULL,
    listing_info TEXT NOT NULL,
    PRIMARY KEY (studio_key, project_id)
);
`

type indexFile struct {
	Version          int              `json:"version"`
	BackfillComplete bool             `json:"backfill_complete"`
	Entries          map[string]Entry `json:"entries"`
}

type indexedEntry struct {
	Entry
	Fingerprint string `db:"source_fingerprint"`
}

func openCatalog(root, accountID string) (*sqlx.DB, error) {
	if !filepath.IsLocal(accountID) || filepath.Base(accountID) != accountID || accountID == "." {
		return nil, fmt.Errorf("invalid project catalog account ID")
	}
	db, err := appdb.Open(filepath.Join(root, accountID, "catalog.sqlite"))
	if err != nil {
		return nil, err
	}
	if err = migrateCatalog(db, filepath.Join(root, "project-indexes", accountID+".json"), accountID); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrateCatalog(db *sqlx.DB, legacyPath, accountID string) error {
	var version int
	if err := db.Get(&version, "PRAGMA user_version"); err != nil {
		return err
	}
	if version == catalogVersion {
		return nil
	}
	if version != 0 && version != 1 {
		return fmt.Errorf("unsupported project catalog version %d", version)
	}
	var entries []indexedEntry
	if version == 0 {
		legacy, err := readIndexFile(legacyPath)
		if err != nil {
			return err
		}
		for _, entry := range legacy.Entries {
			inspected, err := inspectProject(entry.DatabasePath, accountID)
			if err != nil {
				log.Printf("Skipping unverified legacy project index entry %s: %v", entry.DatabasePath, err)
				continue
			}
			entries = append(entries, inspected)
		}
	}
	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Another process may have completed migration during source inspection.
	if err = tx.Get(&version, "PRAGMA user_version"); err != nil {
		return err
	}
	if version == catalogVersion {
		return tx.Commit()
	}
	if version != 0 && version != 1 {
		return fmt.Errorf("unsupported project catalog version %d", version)
	}
	if version == 1 {
		if err = ensureCatalogColumn(tx, "local_projects", "studio_key", "ALTER TABLE local_projects ADD COLUMN studio_key TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
		if err = ensureCatalogColumn(tx, "local_projects", "listing_info", "ALTER TABLE local_projects ADD COLUMN listing_info TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(catalogSchema); err != nil {
		return err
	}
	if version == 1 {
		if err = ensureCatalogColumn(tx, "studios", "attempted_at", "ALTER TABLE studios ADD COLUMN attempted_at TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
		if err = ensureCatalogColumn(tx, "studios", "directory_attempted_at", "ALTER TABLE studios ADD COLUMN directory_attempted_at TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
		if err = ensureCatalogColumn(tx, "studios", "directory_position", "ALTER TABLE studios ADD COLUMN directory_position INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	if version == 0 {
		if err = writeEntries(tx, entries); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", catalogVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

func ensureCatalogColumn(tx *sqlx.Tx, table, column, statement string) error {
	var count int
	if err := tx.Get(&count, "SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?", table, column); err != nil {
		return err
	}
	if count == 0 {
		_, err := tx.Exec(statement)
		return err
	}
	return nil
}

func upsertEntries(db *sqlx.DB, entries []indexedEntry) error {
	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = writeEntries(tx, entries); err != nil {
		return err
	}
	return tx.Commit()
}

func writeEntries(tx *sqlx.Tx, entries []indexedEntry) error {
	const query = `INSERT INTO local_projects (database_key, database_path, project_id, project_name,
		studio_name, working_directory, working_directory_key, updated_at, source_fingerprint)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(database_key) DO UPDATE SET database_path = excluded.database_path,
		project_id = excluded.project_id, project_name = excluded.project_name, studio_name = excluded.studio_name,
		working_directory = excluded.working_directory, working_directory_key = excluded.working_directory_key,
		updated_at = excluded.updated_at, source_fingerprint = excluded.source_fingerprint,
		listing_info = CASE WHEN local_projects.project_id = excluded.project_id AND local_projects.source_fingerprint = excluded.source_fingerprint
		THEN local_projects.listing_info ELSE '' END`
	for _, entry := range entries {
		if _, err := tx.Exec(query, pathKey(entry.DatabasePath), entry.DatabasePath, entry.ProjectID,
			entry.ProjectName, entry.StudioName, entry.WorkingDirectory, pathKey(entry.WorkingDirectory),
			entry.UpdatedAt, entry.Fingerprint); err != nil {
			return err
		}
	}
	return nil
}

func readIndexFile(path string) (indexFile, error) {
	stored := indexFile{Version: indexVersion, Entries: map[string]Entry{}}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return stored, nil
	}
	if err != nil {
		return stored, err
	}
	if err = json.Unmarshal(data, &stored); err != nil {
		log.Printf("Ignoring invalid project index %s: %v", path, err)
		return indexFile{Version: indexVersion, Entries: map[string]Entry{}}, nil
	}
	if stored.Version != indexVersion {
		log.Printf("Ignoring unsupported project index version %d", stored.Version)
		return indexFile{Version: indexVersion, Entries: map[string]Entry{}}, nil
	}
	return stored, nil
}
