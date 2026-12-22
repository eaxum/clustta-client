package services

import (
	"clustta/internal/auth_service"
	"clustta/internal/compatibility"
	"clustta/internal/projectactivity"
	"clustta/internal/projecthttp"
	"clustta/internal/repository"
	"clustta/internal/utils"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/jmoiron/sqlx"
)

const cacheAccountKey = "project_activity_cache_account"
const cacheTimeKey = "project_activity_cache_time"
const cacheRoleKey = "project_activity_cache_role"

func (c *CheckpointService) GetProjectActivity(projectPath, remoteURL, mode, actor, search, cursor string) (projectactivity.Page, error) {
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return projectactivity.Page{}, err
	}
	token := auth_service.GetActiveBearerToken()
	query := projectactivity.Query{Mode: mode, Actor: actor, Search: search, Cursor: cursor}
	if utils.IsValidURL(projectPath) {
		remoteURL = projectPath
		projectPath = ""
	}
	if projectPath != "" && utils.FileExists(projectPath) {
		resolved, err := utils.ResolveProjectRemoteURL(projectPath)
		if err != nil {
			return projectactivity.Page{}, err
		}
		remoteURL = resolved
	}
	if remoteURL == "" {
		return readLocalActivity(projectPath, user.Id, query, false)
	}
	if projectPath != "" && utils.FileExists(projectPath) && cursor == "" {
		if err := clearForeignActivityCache(projectPath, user.Id); err != nil {
			return projectactivity.Page{}, err
		}
	}
	if !projecthttp.HasCapability(remoteURL, compatibility.ProjectActivityCapability) {
		if projectPath != "" && utils.FileExists(projectPath) {
			if page, err := readLocalActivity(projectPath, user.Id, query, true); err == nil {
				return page, nil
			}
		}
		return projectactivity.Page{}, errors.New("project activity unavailable on this host")
	}
	page, status, err := fetchProjectActivity(remoteURL, token, query)
	if err == nil {
		if projectPath != "" && utils.FileExists(projectPath) && cursor == "" && actor == "" && search == "" {
			refreshStarted := time.Now().UTC()
			recent, cacheStatus, cacheErr := fetchProjectActivity(remoteURL, token, projectactivity.Query{Limit: projectactivity.MaxPageSize})
			if cacheErr == nil {
				current, activeErr := auth_service.GetActiveUser()
				if activeErr != nil || current.Id != user.Id {
					return projectactivity.Page{}, errors.New("activity account changed")
				}
				if err := replaceActivityCache(projectPath, user.Id, recent, refreshStarted); err != nil {
					log.Printf("Cache project activity: %v", err)
				}
			} else if cacheStatus == http.StatusUnauthorized || cacheStatus == http.StatusForbidden || cacheStatus == http.StatusNotFound {
				if clearErr := clearActivityCache(projectPath); clearErr != nil {
					return projectactivity.Page{}, clearErr
				}
				return projectactivity.Page{}, cacheErr
			}
		}
		return page, nil
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusNotFound {
		if projectPath != "" && utils.FileExists(projectPath) {
			if clearErr := clearActivityCache(projectPath); clearErr != nil {
				return projectactivity.Page{}, clearErr
			}
		}
		return projectactivity.Page{}, err
	}
	if status == 0 && projectPath != "" && utils.FileExists(projectPath) {
		return readLocalActivity(projectPath, user.Id, query, true)
	}
	return projectactivity.Page{}, err
}

func fetchProjectActivity(remoteURL, token string, query projectactivity.Query) (projectactivity.Page, int, error) {
	var page projectactivity.Page
	values := url.Values{}
	if query.Mode != "" {
		values.Set("mode", query.Mode)
	}
	if query.Actor != "" {
		values.Set("actor", query.Actor)
	}
	if query.Search != "" {
		values.Set("search", query.Search)
	}
	if query.Cursor != "" {
		values.Set("cursor", query.Cursor)
	}
	if query.Limit > 0 {
		values.Set("limit", strconv.Itoa(query.Limit))
	}
	endpoint := remoteURL + "/activity"
	if encoded := values.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return page, 0, err
	}
	auth_service.AttachSpecificBearerToken(req, token)
	resp, err := projecthttp.New(&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return page, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusConflict {
		return page, resp.StatusCode, projectactivity.ErrCursor
	}
	if resp.StatusCode != http.StatusOK {
		return page, resp.StatusCode, fmt.Errorf("project activity request failed (%d)", resp.StatusCode)
	}
	err = json.NewDecoder(resp.Body).Decode(&page)
	return page, resp.StatusCode, err
}

func readLocalActivity(projectPath, account string, query projectactivity.Query, cached bool) (projectactivity.Page, error) {
	if projectPath == "" || !utils.FileExists(projectPath) {
		return projectactivity.Page{}, errors.New("project activity unavailable")
	}
	if err := repository.UpdateProject(projectPath); err != nil {
		return projectactivity.Page{}, err
	}
	db, err := utils.OpenDb(projectPath)
	if err != nil {
		return projectactivity.Page{}, err
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return projectactivity.Page{}, err
	}
	defer tx.Rollback()
	projectID, err := utils.GetProjectId(tx)
	if err != nil {
		return projectactivity.Page{}, err
	}
	user, err := repository.GetUser(tx, account)
	if err != nil {
		return projectactivity.Page{}, err
	}
	scope := projectactivity.Scope{Subject: account, ProjectID: projectID, Admin: user.Role.Name == "admin", ViewCheckpoint: user.Role.ViewCheckpoint, Subscriptions: "[]"}
	var refreshed string
	if cached {
		var cacheAccount string
		if err := tx.Get(&cacheAccount, "SELECT value FROM config WHERE name=?", cacheAccountKey); err != nil || cacheAccount != account {
			return projectactivity.Page{}, errors.New("no authorized offline activity cache")
		}
		if err := tx.Get(&refreshed, "SELECT value FROM config WHERE name=?", cacheTimeKey); err != nil {
			return projectactivity.Page{}, err
		}
		var cacheRole string
		role, err := json.Marshal(user.Role)
		if err != nil {
			return projectactivity.Page{}, err
		}
		if err := tx.Get(&cacheRole, "SELECT value FROM config WHERE name=?", cacheRoleKey); err != nil || cacheRole != string(role) {
			return projectactivity.Page{}, errors.New("project role changed since activity refresh")
		}
		_, revoked, err := repository.ReplicaVisibilityScope(tx, account)
		if err != nil {
			return projectactivity.Page{}, err
		}
		if revoked {
			return projectactivity.Page{}, errors.New("project access revoked")
		}
		// Cached records were already scoped by the host at the last successful read.
		scope.Admin = true
	} else if !scope.Admin {
		assets, err := repository.GetUserAssetsMinimal(tx, account)
		if err != nil {
			return projectactivity.Page{}, err
		}
		ids := []string{}
		for _, asset := range assets {
			ids = append(ids, asset.Id)
		}
		collections, err := repository.GetUserCollectionIDs(tx, assets, account)
		if err != nil {
			return projectactivity.Page{}, err
		}
		a, err := json.Marshal(ids)
		if err != nil {
			return projectactivity.Page{}, err
		}
		b, err := json.Marshal(collections)
		if err != nil {
			return projectactivity.Page{}, err
		}
		scope.Assets, scope.Collections = string(a), string(b)
	}
	page, err := projectactivity.Read(tx, scope, query)
	page.Cached, page.RefreshedAt = cached, refreshed
	return page, err
}

func replaceActivityCache(path, account string, page projectactivity.Page, refreshStarted time.Time) error {
	db, err := utils.OpenDb(path)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := projectactivity.Prepare(tx, false); err != nil {
		return err
	}
	projectID, err := utils.GetProjectId(tx)
	if err != nil {
		return err
	}
	if page.ProjectID != projectID {
		return errors.New("project activity identity changed")
	}
	user, err := repository.GetUser(tx, account)
	if err != nil {
		return err
	}
	role, err := json.Marshal(user.Role)
	if err != nil {
		return err
	}
	var storedRefresh string
	if err := tx.Get(&storedRefresh, "SELECT value FROM config WHERE name=?", cacheTimeKey); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if last, err := time.Parse(time.RFC3339Nano, storedRefresh); err == nil && last.After(refreshStarted) {
		return nil
	}
	if err := deleteActivityCache(tx); err != nil {
		return err
	}
	for i := len(page.Items) - 1; i >= 0; i-- {
		event := page.Items[i]
		if err := projectactivity.Insert(tx, event); err != nil {
			return err
		}
	}
	now := time.Now().UTC()
	for key, value := range map[string]string{cacheAccountKey: account, cacheTimeKey: refreshStarted.Format(time.RFC3339Nano), cacheRoleKey: string(role), projectactivity.StartedKey: page.StartedAt} {
		if _, err := tx.Exec("INSERT INTO config(name,value,mtime) VALUES(?,?,?) ON CONFLICT(name) DO UPDATE SET value=excluded.value,mtime=excluded.mtime", key, value, now.Unix()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func deleteActivityCache(tx *sqlx.Tx) error {
	if _, err := tx.Exec("DELETE FROM project_activity"); err != nil {
		return err
	}
	_, err := tx.Exec("DELETE FROM config WHERE name IN (?,?,?)", cacheAccountKey, cacheTimeKey, cacheRoleKey)
	return err
}

func clearActivityCache(path string) error {
	db, err := utils.OpenDb(path)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var account string
	if err := tx.Get(&account, "SELECT value FROM config WHERE name=?", cacheAccountKey); errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	if err := deleteActivityCache(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func clearForeignActivityCache(path, account string) error {
	db, err := utils.OpenDb(path)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var cachedAccount string
	err = tx.Get(&cachedAccount, "SELECT value FROM config WHERE name=?", cacheAccountKey)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && cachedAccount == account) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := deleteActivityCache(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// applyAssetActivity records local semantic changes in the caller's transaction.
func applyAssetActivity(tx *sqlx.Tx, actorID, actorName string, ids []string, apply func() error) error {
	local, err := projectactivity.IsLocal(tx)
	if err != nil {
		return err
	}
	if !local {
		return apply()
	}
	before := projectactivity.CaptureAssetIDs(tx, ids)
	if err := before.Err(); err != nil {
		return err
	}
	if err := apply(); err != nil {
		return err
	}
	_, err = projectactivity.RecordActivity(tx, actorID, actorName, before)
	return err
}

type localAssetActivity struct {
	actorID  string
	snapshot projectactivity.AssetActivitySnapshot
}

func captureLocalAssetActivity(tx *sqlx.Tx, ids []string) (localAssetActivity, error) {
	local, err := projectactivity.IsLocal(tx)
	if err != nil || !local {
		return localAssetActivity{}, err
	}
	actor, err := auth_service.GetActiveUser()
	if err != nil {
		return localAssetActivity{}, err
	}
	snapshot := projectactivity.CaptureAssetIDs(tx, ids)
	return localAssetActivity{actorID: actor.Id, snapshot: snapshot}, snapshot.Err()
}

func (activity localAssetActivity) Record(tx *sqlx.Tx) error {
	if activity.actorID == "" {
		return nil
	}
	_, err := projectactivity.RecordActivity(tx, activity.actorID, "", activity.snapshot)
	return err
}

type localCollectionActivity struct {
	actorID  string
	snapshot projectactivity.CollectionAssignments
}

func captureLocalCollectionActivity(tx *sqlx.Tx, ids []string) (localCollectionActivity, error) {
	local, err := projectactivity.IsLocal(tx)
	if err != nil || !local {
		return localCollectionActivity{}, err
	}
	actor, err := auth_service.GetActiveUser()
	if err != nil {
		return localCollectionActivity{}, err
	}
	snapshot, err := projectactivity.CaptureCollections(tx, ids)
	return localCollectionActivity{actorID: actor.Id, snapshot: snapshot}, err
}
func (activity localCollectionActivity) Record(tx *sqlx.Tx) error {
	if activity.actorID == "" {
		return nil
	}
	return activity.snapshot.Record(tx, activity.actorID, "")
}
