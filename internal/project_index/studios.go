package projectindex

import (
	"encoding/json"
	"log"
	"sync"
	"time"

	"clustta/internal/auth_service"
	"clustta/internal/settings"

	"github.com/jmoiron/sqlx"
)

const studioDirectoryTTL = 5 * time.Minute

var studioDirectoryMu sync.Mutex

// ReadCachedStudios returns persisted studios from the local catalog without network calls.
func ReadCachedStudios() ([]settings.Studio, error) {
	account, err := auth_service.GetActiveAccountToken()
	if err != nil {
		return nil, err
	}
	activation := activationGeneration.Load()
	var cached []settings.Studio
	err = withAccountIndex(account.User.Id, activation, func(db *sqlx.DB) error {
		var readErr error
		cached, _, readErr = readStudioDirectory(db)
		return readErr
	})
	if err != nil {
		return nil, err
	}
	if len(cached) > 0 {
		return cached, nil
	}
	legacy, err := settings.GetCachedStudios()
	if err != nil {
		return nil, err
	}
	if legacy == nil {
		return []settings.Studio{}, nil
	}
	return legacy, nil
}

func ListStudios(force bool) ([]settings.Studio, error) {
	studioDirectoryMu.Lock()
	defer studioDirectoryMu.Unlock()
	account, err := auth_service.GetActiveAccountToken()
	if err != nil {
		return nil, err
	}
	activation := activationGeneration.Load()
	var cached []settings.Studio
	var attemptedAt time.Time
	err = withAccountIndex(account.User.Id, activation, func(db *sqlx.DB) error {
		var err error
		cached, attemptedAt, err = readStudioDirectory(db)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !force && len(cached) > 0 && time.Since(attemptedAt) < studioDirectoryTTL {
		return cached, nil
	}
	started := time.Now().UTC()
	var revoked bool
	studios, discoveryErr := settings.DiscoverStudios(account)
	if discoveryErr != nil {
		log.Printf("Failed to refresh studio directory: %v", discoveryErr)
		if len(cached) > 0 {
			studios = cached
		} else {
			legacy, err := settings.GetCachedStudios()
			if err != nil {
				return nil, err
			}
			if len(legacy) > 0 {
				studios = legacy
			}
		}
	}
	err = withAccountIndex(account.User.Id, activation, func(db *sqlx.DB) error {
		if discoveryErr != nil && len(cached) > 0 {
			if _, err := db.Exec(`UPDATE studios SET directory_attempted_at = ? WHERE metadata <> '' AND directory_attempted_at < ?`, started.Format(time.RFC3339Nano), started.Format(time.RFC3339Nano)); err != nil {
				return err
			}
		} else {
			var err error
			revoked, err = writeStudioDirectory(db, studios, started, discoveryErr == nil)
			if err != nil {
				return err
			}
		}
		var err error
		studios, _, err = readStudioDirectory(db)
		return err
	})
	if err != nil {
		return nil, err
	}
	if revoked {
		NotifyPowerSearchChanged()
	}
	return studios, nil
}

func readStudioDirectory(db *sqlx.DB) ([]settings.Studio, time.Time, error) {
	var rows []struct {
		Metadata    string `db:"metadata"`
		AttemptedAt string `db:"directory_attempted_at"`
	}
	if err := db.Select(&rows, `SELECT metadata, directory_attempted_at FROM studios WHERE metadata <> '' ORDER BY directory_position, studio_key`); err != nil {
		return nil, time.Time{}, err
	}
	studios := make([]settings.Studio, 0, len(rows))
	var attemptedAt time.Time
	for _, row := range rows {
		var studio settings.Studio
		if err := json.Unmarshal([]byte(row.Metadata), &studio); err != nil {
			return nil, time.Time{}, err
		}
		studios = append(studios, studio)
		if at, err := time.Parse(time.RFC3339Nano, row.AttemptedAt); err == nil && at.After(attemptedAt) {
			attemptedAt = at
		}
	}
	return studios, attemptedAt, nil
}

func writeStudioDirectory(db *sqlx.DB, studios []settings.Studio, started time.Time, authoritative bool) (bool, error) {
	tx, err := db.Beginx()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var existing []struct {
		Key         string `db:"studio_key"`
		RefreshedAt string `db:"directory_refreshed_at"`
	}
	if err = tx.Select(&existing, `SELECT studio_key, directory_refreshed_at FROM studios WHERE metadata <> '' OR (refreshed_at <> '' AND revoked = 0)`); err != nil {
		return false, err
	}
	for _, row := range existing {
		if at, err := time.Parse(time.RFC3339Nano, row.RefreshedAt); err == nil && at.After(started) {
			return false, nil
		}
	}
	seen := map[string]bool{}
	refreshedAt := ""
	if authoritative {
		refreshedAt = started.Format(time.RFC3339Nano)
	}
	for i, studio := range studios {
		key := studioKey(studio.Id, studio.Name)
		data, err := json.Marshal(studio)
		if err != nil {
			return false, err
		}
		seen[key] = true
		if _, err = tx.Exec(`INSERT INTO studios (studio_key, studio_name, metadata, directory_refreshed_at, directory_attempted_at, directory_position)
			VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(studio_key) DO UPDATE SET studio_name = excluded.studio_name,
			metadata = excluded.metadata, directory_refreshed_at = excluded.directory_refreshed_at,
			directory_attempted_at = excluded.directory_attempted_at, directory_position = excluded.directory_position`,
			key, studio.Name, data, refreshedAt, started.Format(time.RFC3339Nano), i); err != nil {
			return false, err
		}
	}
	revoked := false
	if authoritative {
		for _, row := range existing {
			if seen[row.Key] {
				continue
			}
			revoked = true
			if _, err = tx.Exec(`DELETE FROM projects WHERE studio_key = ?`, row.Key); err != nil {
				return false, err
			}
			if _, err = tx.Exec(`UPDATE studios SET metadata = '', revoked = 1, refresh_generation = refresh_generation + 1 WHERE studio_key = ?`, row.Key); err != nil {
				return false, err
			}
		}
	}
	return revoked, tx.Commit()
}
