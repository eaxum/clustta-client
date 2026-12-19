package projectindex

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"clustta/internal/repository"

	"github.com/jmoiron/sqlx"
)

const personalStudioKey = "personal"

type StudioProjectsSnapshot struct {
	Projects    []repository.ProjectInfo `json:"projects"`
	Available   bool                     `json:"available"`
	Stale       bool                     `json:"stale"`
	RefreshedAt string                   `json:"refreshed_at"`
	AttemptedAt string                   `json:"attempted_at"`
	Error       string                   `json:"error"`
}

type StudioRefresh struct {
	accountID  string
	studioKey  string
	studioName string
	activation uint64
	generation int64
}

type LocalListing struct {
	DatabasePath string
	Project      repository.ProjectInfo
	Fingerprint  string
	UpdatedAt    string
}

type studioState struct {
	RefreshedAt    string `db:"refreshed_at"`
	AttemptedAt    string `db:"attempted_at"`
	LocalAvailable bool   `db:"local_available"`
	RefreshError   string `db:"refresh_error"`
	Revoked        bool   `db:"revoked"`
}

func studioKey(studioID, studioName string) string {
	if studioName == "Personal" {
		return personalStudioKey
	}
	if studioID != "" {
		return studioID
	}
	return "name:" + studioName
}

func ReadCachedStudioProjects(accountID, studioID, studioName string) (StudioProjectsSnapshot, error) {
	snapshot := StudioProjectsSnapshot{Projects: []repository.ProjectInfo{}}
	err := withAccountIndex(accountID, activationGeneration.Load(), func(db *sqlx.DB) error {
		var err error
		snapshot, err = readStudioSnapshot(db, studioKey(studioID, studioName), studioName)
		return err
	})
	return snapshot, err
}

func BeginStudioRefresh(accountID, studioID, studioName string) (StudioRefresh, []LocalListing, error) {
	refresh := StudioRefresh{
		accountID: accountID, studioKey: studioKey(studioID, studioName), studioName: studioName,
		activation: activationGeneration.Load(),
	}
	var listings []LocalListing
	err := withAccountIndex(accountID, refresh.activation, func(db *sqlx.DB) error {
		tx, err := db.Beginx()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err = tx.Exec(`INSERT INTO studios (studio_key, studio_name, refresh_generation) VALUES (?, ?, 1)
			ON CONFLICT(studio_key) DO UPDATE SET studio_name = excluded.studio_name, refresh_generation = refresh_generation + 1`, refresh.studioKey, studioName); err != nil {
			return err
		}
		if err = tx.Get(&refresh.generation, `SELECT refresh_generation FROM studios WHERE studio_key = ?`, refresh.studioKey); err != nil {
			return err
		}
		listings, err = readLocalListings(tx, refresh.studioKey, studioName)
		if err != nil {
			return err
		}
		return tx.Commit()
	})
	return refresh, listings, err
}

type StudioRefreshResult struct {
	Remote        []repository.ProjectInfo
	RemoteSuccess bool
	Revoked       bool
	Local         []LocalListing
	LocalRoot     string
	LocalSuccess  bool
	PreviousLocal []LocalListing
	RefreshError  string
}

func FinishStudioRefresh(refresh StudioRefresh, result StudioRefreshResult) (StudioProjectsSnapshot, error) {
	var snapshot StudioProjectsSnapshot
	var membershipChanged bool
	err := withAccountIndex(refresh.accountID, refresh.activation, func(db *sqlx.DB) error {
		tx, err := db.Beginx()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		var generation int64
		if err = tx.Get(&generation, `SELECT refresh_generation FROM studios WHERE studio_key = ?`, refresh.studioKey); err != nil {
			return err
		}
		if generation != refresh.generation {
			return errors.New("studio refresh was superseded")
		}
		membershipChanged, err = reconcileRemoteProjects(tx, refresh, result)
		if err != nil {
			return err
		}
		if result.LocalSuccess {
			if err = reconcileLocalListings(tx, refresh, result); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(`UPDATE studios SET refresh_error = ?, attempted_at = ?, local_available = CASE WHEN ? THEN 1 ELSE local_available END WHERE studio_key = ?`, result.RefreshError, time.Now().UTC().Format(time.RFC3339Nano), result.LocalSuccess, refresh.studioKey); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		snapshot, err = readStudioSnapshot(db, refresh.studioKey, refresh.studioName)
		return err
	})
	if err == nil && membershipChanged {
		NotifyPowerSearchChanged()
	}
	return snapshot, err
}

func reconcileRemoteProjects(tx *sqlx.Tx, refresh StudioRefresh, result StudioRefreshResult) (bool, error) {
	if !result.RemoteSuccess && !result.Revoked {
		return false, nil
	}
	if result.Revoked {
		if _, err := tx.Exec("DELETE FROM projects WHERE studio_key = ?", refresh.studioKey); err != nil {
			return false, err
		}
		updated, err := tx.Exec("UPDATE studios SET revoked = 1 WHERE studio_key = ? AND revoked = 0", refresh.studioKey)
		if err != nil {
			return false, err
		}
		changed, err := updated.RowsAffected()
		return changed > 0, err
	}

	var firstSnapshot bool
	if err := tx.Get(&firstSnapshot, "SELECT refreshed_at = '' AND revoked = 0 FROM studios WHERE studio_key = ?", refresh.studioKey); err != nil {
		return false, err
	}
	seen := make(map[string]bool, len(result.Remote))
	for _, project := range result.Remote {
		if project.Id == "" || seen[project.Id] {
			return false, errors.New("remote project listing has a missing or duplicate project ID")
		}
		seen[project.Id] = true
		data, err := json.Marshal(project)
		if err != nil {
			return false, err
		}
		if _, err := tx.Exec(`INSERT INTO projects (studio_key, project_id, listing_info) VALUES (?, ?, ?)
			ON CONFLICT(studio_key, project_id) DO UPDATE SET listing_info = excluded.listing_info
			WHERE projects.listing_info <> excluded.listing_info`, refresh.studioKey, project.Id, data); err != nil {
			return false, err
		}
	}
	ids, err := json.Marshal(seen)
	if err != nil {
		return false, err
	}
	removed, err := tx.Exec("DELETE FROM projects WHERE studio_key = ? AND project_id NOT IN (SELECT key FROM json_each(?))", refresh.studioKey, string(ids))
	if err != nil {
		return false, err
	}
	count, err := removed.RowsAffected()
	if err != nil {
		return false, err
	}
	_, err = tx.Exec("UPDATE studios SET refreshed_at = ?, revoked = 0 WHERE studio_key = ?", time.Now().UTC().Format(time.RFC3339Nano), refresh.studioKey)
	return firstSnapshot || count > 0, err
}

type listingReader interface {
	Select(dest interface{}, query string, args ...interface{}) error
}

func readLocalListings(db listingReader, key, name string) ([]LocalListing, error) {
	var rows []struct {
		DatabasePath string `db:"database_path"`
		Fingerprint  string `db:"source_fingerprint"`
		UpdatedAt    string `db:"updated_at"`
		ListingInfo  string `db:"listing_info"`
	}
	err := db.Select(&rows, `SELECT database_path, source_fingerprint, updated_at, listing_info FROM local_projects
		WHERE studio_key = ? OR (studio_key = '' AND studio_name = ?) ORDER BY database_key`, key, name)
	if err != nil {
		return nil, err
	}
	listings := make([]LocalListing, 0, len(rows))
	for _, row := range rows {
		listing := LocalListing{DatabasePath: row.DatabasePath, Fingerprint: row.Fingerprint, UpdatedAt: row.UpdatedAt}
		if row.ListingInfo != "" {
			if err = json.Unmarshal([]byte(row.ListingInfo), &listing.Project); err != nil {
				return nil, err
			}
		}
		listings = append(listings, listing)
	}
	return listings, nil
}

func reconcileLocalListings(tx *sqlx.Tx, refresh StudioRefresh, result StudioRefreshResult) error {
	previous := make(map[string]indexedEntry, len(result.PreviousLocal))
	for _, entry := range result.PreviousLocal {
		previous[pathKey(entry.DatabasePath)] = indexedEntry{Entry: Entry{UpdatedAt: entry.UpdatedAt}}
	}
	seen := map[string]bool{}
	for _, listing := range result.Local {
		key := pathKey(listing.DatabasePath)
		seen[key] = true
		unchanged, err := catalogEntryUnchanged(tx, key, previous)
		if err != nil {
			return err
		}
		if !unchanged {
			continue
		}
		fingerprint, err := sourceFingerprint(listing.DatabasePath)
		if err != nil || fingerprint != listing.Fingerprint {
			if _, err = tx.Exec("UPDATE local_projects SET listing_info = '', source_fingerprint = '' WHERE database_key = ?", key); err != nil {
				return err
			}
			continue
		}
		if listing.UpdatedAt != "" {
			continue
		}
		project := listing.Project
		entry, err := prepareEntry(Entry{ProjectID: project.Id, ProjectName: project.Name, StudioName: refresh.studioName, DatabasePath: listing.DatabasePath, WorkingDirectory: project.WorkingDirectory})
		if err != nil {
			return err
		}
		if err = writeEntries(tx, []indexedEntry{{Entry: entry, Fingerprint: fingerprint}}); err != nil {
			return err
		}
		data, err := json.Marshal(project)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(`UPDATE local_projects SET studio_key = ?, listing_info = ? WHERE database_key = ?`, refresh.studioKey, data, key); err != nil {
			return err
		}
	}
	root, err := canonicalPath(result.LocalRoot)
	if err != nil {
		return err
	}
	for _, old := range result.PreviousLocal {
		key := pathKey(old.DatabasePath)
		if seen[key] || !withinRoots(old.DatabasePath, []string{root}) {
			continue
		}
		unchanged, err := catalogEntryUnchanged(tx, key, previous)
		if err != nil {
			return err
		}
		if unchanged {
			if _, err = os.Stat(old.DatabasePath); os.IsNotExist(err) {
				_, err = tx.Exec(`DELETE FROM local_projects WHERE database_key = ?`, key)
			} else {
				_, err = tx.Exec(`UPDATE local_projects SET listing_info = '', source_fingerprint = '' WHERE database_key = ?`, key)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func readStudioSnapshot(db *sqlx.DB, key, name string) (StudioProjectsSnapshot, error) {
	snapshot := StudioProjectsSnapshot{Projects: []repository.ProjectInfo{}}
	tx, err := db.Beginx()
	if err != nil {
		return snapshot, err
	}
	defer tx.Rollback()
	var state studioState
	err = tx.Get(&state, `SELECT refreshed_at, attempted_at, local_available, refresh_error, revoked FROM studios WHERE studio_key = ?`, key)
	if errors.Is(err, sql.ErrNoRows) {
		return snapshot, nil
	}
	if err != nil {
		return snapshot, err
	}
	snapshot.Available = state.RefreshedAt != "" || state.LocalAvailable || state.Revoked
	snapshot.RefreshedAt = state.RefreshedAt
	snapshot.AttemptedAt = state.AttemptedAt
	snapshot.Stale = state.RefreshError != ""
	snapshot.Error = state.RefreshError
	var rows []string
	if err = tx.Select(&rows, `SELECT listing_info FROM projects WHERE studio_key = ? ORDER BY project_id`, key); err != nil {
		return snapshot, err
	}
	remote := make([]repository.ProjectInfo, 0, len(rows))
	for _, row := range rows {
		var project repository.ProjectInfo
		if err = json.Unmarshal([]byte(row), &project); err != nil {
			return snapshot, err
		}
		remote = append(remote, project)
	}
	local, err := readLocalListings(tx, key, name)
	if err != nil {
		return snapshot, err
	}
	snapshot.Projects = mergeListings(remote, local, name == "Personal", state)
	return snapshot, tx.Commit()
}

func mergeListings(remote []repository.ProjectInfo, local []LocalListing, personal bool, state studioState) []repository.ProjectInfo {
	projects := make([]repository.ProjectInfo, 0, len(remote)+len(local))
	byID := make(map[string]repository.ProjectInfo, len(local))
	for _, listing := range local {
		if listing.Project.Id != "" {
			byID[listing.Project.Id] = listing.Project
		}
	}
	for _, project := range remote {
		if replica, ok := byID[project.Id]; ok && replica.HasRemote {
			if personal {
				replica.Role = project.Role
				replica.OwnerName = project.OwnerName
				replica.Remote = project.Remote
				project = replica
			} else {
				project.Uri = replica.Uri
				project.WorkingDirectory = replica.WorkingDirectory
				project.SyncToken = replica.SyncToken
				project.IsDownloaded = true
				project.IsUnsynced = replica.IsUnsynced
				project.Version = replica.Version
				project.IgnoreList = replica.IgnoreList
			}
			delete(byID, project.Id)
		}
		project.IsOffline = state.RefreshError != ""
		projects = append(projects, project)
	}
	for _, listing := range local {
		project, ok := byID[listing.Project.Id]
		if !ok {
			continue
		}
		delete(byID, project.Id)
		if (personal && !project.HasRemote) || (state.RefreshedAt == "" && !state.Revoked) {
			if personal && !project.HasRemote && project.Role == "" {
				project.Role = "owner"
			}
			projects = append(projects, project)
		}
	}
	return projects
}

// LocalFingerprint identifies a source database and its current WAL state.
func LocalFingerprint(path string) (string, string, error) {
	canonical, err := canonicalPath(path)
	if err != nil {
		return "", "", err
	}
	fingerprint, err := sourceFingerprint(canonical)
	return filepath.Clean(canonical), fingerprint, err
}

// RemoveRemoteProjectMembership removes a confirmed remote deletion or departure.
func RemoveRemoteProjectMembership(accountID, remoteURL string) error {
	var changed int64
	err := withAccountIndex(accountID, activationGeneration.Load(), func(db *sqlx.DB) error {
		result, err := db.Exec("DELETE FROM projects WHERE json_extract(listing_info, '$.remote') = ?", remoteURL)
		if err != nil {
			return err
		}
		changed, err = result.RowsAffected()
		return err
	})
	if err == nil && changed > 0 {
		NotifyPowerSearchChanged()
	}
	return err
}
