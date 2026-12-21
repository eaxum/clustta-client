package projectindex

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"clustta/internal/auth_service"
	"clustta/internal/repository"
	"clustta/internal/utils"

	"github.com/jmoiron/sqlx"
)

const (
	searchIdleTimeout = 30 * time.Second
	searchPageLimit   = 50
	searchMaxResults  = 1000
)

type SearchRequest struct {
	SessionID       string `json:"session_id"`
	StudioID        string `json:"studio_id"`
	StudioName      string `json:"studio_name"`
	Query           string `json:"query"`
	Offset          int    `json:"offset"`
	IncludeProjects bool   `json:"include_projects"`
}

type SearchResult struct {
	ID          string `json:"id" db:"item_id"`
	ItemType    string `json:"item_type" db:"item_type"`
	Name        string `json:"name" db:"name"`
	Extension   string `json:"extension" db:"extension"`
	Path        string `json:"path" db:"path"`
	ProjectID   string `json:"project_id" db:"-"`
	ProjectName string `json:"project_name" db:"-"`
	ProjectURI  string `json:"project_uri" db:"-"`
	StudioID    string `json:"studio_id" db:"-"`
	StudioName  string `json:"studio_name" db:"-"`
	Rank        int    `json:"-" db:"rank"`
}

type SearchPage struct {
	Results    []SearchResult `json:"results"`
	HasMore    bool           `json:"has_more"`
	Incomplete bool           `json:"incomplete"`
	Truncated  bool           `json:"truncated"`
}

type searchSource struct {
	ProjectID    string `db:"project_id"`
	StudioName   string `db:"studio_name"`
	DatabasePath string `db:"database_path"`
	StudioKey    string `db:"resolved_studio_key"`
	Revoked      bool   `db:"revoked"`
	Refreshed    bool   `db:"refreshed"`
	RemoteMember bool   `db:"remote_member"`
	Ambiguous    bool   `db:"ambiguous"`
}

func (source searchSource) studioID() string {
	if source.StudioKey == personalStudioKey || strings.HasPrefix(source.StudioKey, "name:") {
		return ""
	}
	return source.StudioKey
}

func searchSources(accountID, studioID, studioName string, generation uint64) ([]searchSource, error) {
	var sources []searchSource
	err := withAccountIndex(accountID, generation, func(db *sqlx.DB) error {
		var err error
		sources, err = readSearchSources(db, studioID, studioName)
		return err
	})
	return sources, err
}

func readSearchSources(db *sqlx.DB, studioID, studioName string) ([]searchSource, error) {
	var sources []searchSource
	err := db.Select(&sources, `SELECT l.project_id, l.studio_name, l.database_path,
			COALESCE(s.studio_key, l.studio_key) AS resolved_studio_key,
			COALESCE(s.revoked, 0) AS revoked, COALESCE(s.refreshed_at <> '', 0) AS refreshed,
			EXISTS(SELECT 1 FROM projects p WHERE p.studio_key = s.studio_key AND p.project_id = l.project_id) AS remote_member,
			(l.studio_key = '' AND (SELECT COUNT(*) FROM studios WHERE studio_name = l.studio_name) > 1) AS ambiguous
			FROM local_projects l LEFT JOIN studios s ON s.studio_key = CASE
				WHEN l.studio_key <> '' THEN l.studio_key
				ELSE (SELECT studio_key FROM studios WHERE studio_name = l.studio_name ORDER BY studio_key LIMIT 1) END
			WHERE (? = '' AND ? = '') OR (COALESCE(s.studio_key, l.studio_key) = ?)
				OR (l.studio_key = '' AND s.studio_key IS NULL AND l.studio_name = ?)
				OR (? = '' AND ? <> '' AND l.studio_name = ?)
			ORDER BY l.database_key`, studioID, studioName, studioKey(studioID, studioName), studioName, studioID, studioName, studioName)
	return sources, err
}

func (source searchSource) allowed(hasRemote bool) bool {
	if source.Ambiguous {
		return false
	}
	if source.StudioName == "Personal" && !hasRemote {
		return true
	}
	return !source.Revoked && (!source.Refreshed || source.RemoteMember)
}

type searchConnection struct {
	db   *sqlx.DB
	info os.FileInfo
}

type searchSession struct {
	accountID, owner, studioID, studioName string
	generation                             uint64
	request                                uint64
	cancel                                 context.CancelFunc
	timer                                  *time.Timer
	work                                   sync.Mutex
	connections                            map[string]searchConnection
}

var searchState struct {
	sync.Mutex
	session *searchSession
}

// ClosePowerSearch cancels the current session and releases all database handles.
func ClosePowerSearch(owner string) {
	searchState.Lock()
	defer searchState.Unlock()
	if session := searchState.session; session != nil && (owner == "" || owner == session.owner) {
		closeSearchLocked(session)
	}
}

func closeSearchLocked(session *searchSession) {
	searchState.session = nil
	session.cancel()
	if session.timer != nil {
		session.timer.Stop()
	}
	session.work.Lock()
	defer session.work.Unlock()
	for key := range session.connections {
		session.closeConnection(key)
	}
}

func (session *searchSession) closeConnection(key string) {
	if connection, ok := session.connections[key]; ok {
		if err := connection.db.Close(); err != nil {
			log.Printf("Failed to close power search source: %v", err)
		}
		delete(session.connections, key)
	}
}

func (session *searchSession) connection(path string) (*sqlx.DB, error) {
	key := pathKey(path)
	info, err := os.Stat(path)
	if err != nil {
		session.closeConnection(key)
		return nil, err
	}
	if connection, ok := session.connections[key]; ok {
		if sameSearchFile(info, connection.info) {
			return connection.db, nil
		}
		session.closeConnection(key)
	}
	db, err := utils.OpenDbReadOnly(path)
	if err != nil {
		return nil, err
	}
	// Cache the file identity before a later Windows path replacement.
	if !os.SameFile(info, info) {
		db.Close()
		return nil, errors.New("cannot identify project database")
	}
	session.connections[key] = searchConnection{db: db, info: info}
	return db, nil
}

func sameSearchFile(current, previous os.FileInfo) bool {
	return os.SameFile(current, previous) && current.Size() == previous.Size() && current.ModTime().Equal(previous.ModTime())
}

// Search queries eligible downloaded project databases using session-scoped handles.
func Search(ctx context.Context, request SearchRequest) (SearchPage, error) {
	page := SearchPage{Results: []SearchResult{}}
	query := strings.ToLower(strings.TrimSpace(request.Query))
	if query == "" {
		ClosePowerSearch(request.SessionID)
		return page, nil
	}
	if request.SessionID == "" || request.Offset < 0 || request.Offset >= searchMaxResults {
		return page, errors.New("invalid search request")
	}
	if err := ctx.Err(); err != nil {
		return page, err
	}
	generation := activationGeneration.Load()
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return page, err
	}

	searchState.Lock()
	if generation != activationGeneration.Load() {
		searchState.Unlock()
		return page, context.Canceled
	}
	session := searchState.session
	if session != nil && (session.owner != request.SessionID || session.accountID != user.Id ||
		session.generation != generation || session.studioID != request.StudioID || session.studioName != request.StudioName) {
		closeSearchLocked(session)
		session = nil
	}
	if session == nil {
		session = &searchSession{accountID: user.Id, owner: request.SessionID, studioID: request.StudioID,
			studioName: request.StudioName, generation: generation, connections: make(map[string]searchConnection)}
		searchState.session = session
	} else {
		session.cancel()
		if session.timer != nil {
			session.timer.Stop()
		}
	}
	session.request++
	requestID := session.request
	ctx, cancel := context.WithCancel(ctx)
	session.cancel = cancel
	searchState.Unlock()
	defer cancel()

	session.work.Lock()
	page, err = session.search(ctx, request, query)
	session.work.Unlock()

	searchState.Lock()
	defer searchState.Unlock()
	if searchState.session != session || session.request != requestID || generation != activationGeneration.Load() {
		return SearchPage{}, context.Canceled
	}
	session.timer = time.AfterFunc(searchIdleTimeout, func() {
		searchState.Lock()
		defer searchState.Unlock()
		if searchState.session == session && session.request == requestID {
			closeSearchLocked(session)
		}
	})
	if ctx.Err() != nil {
		return SearchPage{}, ctx.Err()
	}
	return page, err
}

func (session *searchSession) search(ctx context.Context, request SearchRequest, query string) (SearchPage, error) {
	page := SearchPage{Results: []SearchResult{}}
	if err := ctx.Err(); err != nil {
		return page, err
	}
	if err := EnsureLocalProjects(); err != nil {
		page.Incomplete = true
	}
	sources, err := searchSources(session.accountID, session.studioID, session.studioName, session.generation)
	if err != nil {
		return page, err
	}
	eligible := make(map[string]bool, len(sources))
	for _, source := range sources {
		eligible[pathKey(source.DatabasePath)] = true
	}
	for key := range session.connections {
		if !eligible[key] {
			session.closeConnection(key)
		}
	}

	limit := min(request.Offset+searchPageLimit+1, searchMaxResults+1)
	results := make([]SearchResult, 0, limit)
	for _, source := range sources {
		if err := ctx.Err(); err != nil {
			return page, err
		}
		if source.StudioName != "Personal" && !source.allowed(true) {
			session.closeConnection(pathKey(source.DatabasePath))
			continue
		}
		if isSearchSourceMutating(source.DatabasePath) {
			session.closeConnection(pathKey(source.DatabasePath))
			page.Incomplete = true
			continue
		}
		db, err := session.connection(source.DatabasePath)
		if err != nil {
			page.Incomplete = true
			continue
		}
		matches, err := searchProject(ctx, db, source, session.accountID, request.IncludeProjects, query, limit)
		if err != nil {
			session.closeConnection(pathKey(source.DatabasePath))
			if !errors.Is(err, errProjectNotVisible) {
				page.Incomplete = true
			}
			continue
		}
		results = append(results, matches...)
		sortSearchResults(results)
		if len(results) > limit {
			results = results[:limit]
		}
	}
	if err := ctx.Err(); err != nil {
		return page, err
	}
	// A catalog refresh may revoke a project while its source query is running.
	current, err := searchSources(session.accountID, session.studioID, session.studioName, session.generation)
	if err != nil {
		return page, err
	}
	if !sameSearchSources(sources, current) {
		return page, errors.New("project access changed during search; retry")
	}
	if request.Offset < len(results) {
		end := min(request.Offset+searchPageLimit, len(results), searchMaxResults)
		page.Results = results[request.Offset:end]
		page.HasMore = end < min(len(results), searchMaxResults)
		page.Truncated = len(results) > searchMaxResults
	}
	return page, nil
}

func sameSearchSources(before, after []searchSource) bool {
	if len(before) != len(after) {
		return false
	}
	for i := range before {
		if before[i] != after[i] {
			return false
		}
	}
	return true
}

func searchProject(ctx context.Context, db *sqlx.DB, source searchSource, accountID string, includeProject bool, query string, limit int) ([]SearchResult, error) {
	tx, err := db.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	header, err := authorizeSearchSource(tx, source, accountID)
	if err != nil {
		return nil, err
	}
	assetIDs, collectionIDs, err := searchVisibility(tx, accountID, header.ViewAsset)
	if err != nil {
		return nil, err
	}
	matches, err := querySearchItems(ctx, tx, header.ViewAsset, assetIDs, collectionIDs, query, limit)
	if err != nil {
		return nil, err
	}
	if includeProject {
		if rank, matched := searchRank(query, header.Name); matched {
			matches = append(matches, SearchResult{ID: source.ProjectID, ItemType: "project", Name: header.Name, Rank: rank})
		}
	}
	for i := range matches {
		matches[i].ProjectID = source.ProjectID
		matches[i].ProjectName = header.Name
		matches[i].ProjectURI = source.DatabasePath
		matches[i].StudioID = source.studioID()
		matches[i].StudioName = source.StudioName
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return matches, nil
}

type searchProjectHeader struct {
	ID         string `db:"project_id"`
	Name       string `db:"project_name"`
	StudioName string `db:"studio_name"`
	Remote     string `db:"remote"`
	ViewAsset  bool   `db:"view_asset"`
}

func authorizeSearchSource(tx *sqlx.Tx, source searchSource, accountID string) (searchProjectHeader, error) {
	var header searchProjectHeader
	err := tx.Get(&header, `SELECT COALESCE((SELECT value FROM config WHERE name = 'project_id'), '') AS project_id,
		COALESCE((SELECT value FROM config WHERE name = 'project_name'), '') AS project_name,
		COALESCE((SELECT value FROM config WHERE name = 'studio_name'),
			(SELECT value FROM config WHERE name = 'server_name'), 'Personal') AS studio_name,
		COALESCE((SELECT value FROM config WHERE name = 'remote'), '') AS remote,
		r.view_asset FROM user u JOIN role r ON r.id = u.role_id WHERE u.id = ?`, accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return header, errProjectNotVisible
	}
	if err != nil {
		return header, err
	}
	if header.ID != source.ProjectID || header.StudioName != source.StudioName || !source.allowed(header.Remote != "") {
		return header, errProjectNotVisible
	}
	var revoked bool
	_ = tx.Get(&revoked, "SELECT access_revoked FROM replica_state WHERE account_id = ? AND project_id = ?", accountID, header.ID)
	if revoked {
		return header, errProjectNotVisible
	}
	if header.Name == "" {
		header.Name = strings.Split(filepath.Base(source.DatabasePath), ".")[0]
	}
	return header, nil
}

func searchVisibility(tx *sqlx.Tx, accountID string, viewAll bool) ([]string, []string, error) {
	var hasReplicaState bool
	if err := tx.Get(&hasReplicaState, "SELECT EXISTS (SELECT 1 FROM replica_state WHERE account_id = ?)", accountID); err != nil {
		return nil, nil, err
	}
	if viewAll {
		if !hasReplicaState {
			return nil, nil, nil
		}
		assetIDs := []string{}
		colIDs := []string{}
		if err := tx.Select(&assetIDs, "SELECT entity_id FROM replica_visibility WHERE account_id = ? AND scope = 'asset'", accountID); err != nil {
			return nil, nil, err
		}
		if err := tx.Select(&colIDs, "SELECT entity_id FROM replica_visibility WHERE account_id = ? AND scope = 'collection'", accountID); err != nil {
			return nil, nil, err
		}
		return assetIDs, colIDs, nil
	}
	assets, err := repository.GetUserAssetsMinimal(tx, accountID)
	if err != nil {
		return nil, nil, err
	}
	collections, err := repository.GetUserCollectionIDs(tx, assets, accountID)
	if err != nil {
		return nil, nil, err
	}
	assetIDs := make([]string, 0, len(assets))
	for _, asset := range assets {
		assetIDs = append(assetIDs, asset.Id)
	}
	if !hasReplicaState {
		return assetIDs, collections, nil
	}
	allowedAssets := []string{}
	if err := tx.Select(&allowedAssets, "SELECT entity_id FROM replica_visibility WHERE account_id = ? AND scope = 'asset'", accountID); err != nil {
		return nil, nil, err
	}
	allowedAssetSet := make(map[string]bool, len(allowedAssets))
	for _, id := range allowedAssets {
		allowedAssetSet[id] = true
	}
	filteredAssets := make([]string, 0, len(assetIDs))
	for _, id := range assetIDs {
		if allowedAssetSet[id] {
			filteredAssets = append(filteredAssets, id)
		}
	}
	allowedCols := []string{}
	if err := tx.Select(&allowedCols, "SELECT entity_id FROM replica_visibility WHERE account_id = ? AND scope = 'collection'", accountID); err != nil {
		return nil, nil, err
	}
	allowedColSet := make(map[string]bool, len(allowedCols))
	for _, id := range allowedCols {
		allowedColSet[id] = true
	}
	filteredCols := make([]string, 0, len(collections))
	for _, id := range collections {
		if allowedColSet[id] {
			filteredCols = append(filteredCols, id)
		}
	}
	return filteredAssets, filteredCols, nil
}

const searchItemSQL = `WITH items AS (
	SELECT a.id AS item_id, 'asset' AS item_type, a.name, a.extension,
		COALESCE(NULLIF(c.collection_path, ''), '/') || a.name || a.extension AS path
	FROM asset a LEFT JOIN collection c ON c.id = a.collection_id
	WHERE a.trashed = 0 AND (?2 OR a.id IN (SELECT value FROM json_each(?3)))
	UNION ALL
	SELECT id, 'collection', name, '', collection_path FROM collection
	WHERE trashed = 0 AND (?4 OR id IN (SELECT value FROM json_each(?5)))
), ranked AS (
	SELECT *, CASE
		WHEN lower(name) = ?1 OR lower(name || extension) = ?1 OR lower(path) = ?1 THEN 0
		WHEN instr(lower(name || extension), ?1) = 1 OR instr(lower(path), ?1) = 1 THEN 1
		ELSE 2 END AS rank FROM items
	WHERE ?6 OR instr(lower(name || extension), ?1) > 0 OR instr(lower(path), ?1) > 0
)
SELECT * FROM ranked ORDER BY rank, name COLLATE BINARY, path COLLATE BINARY, item_type COLLATE BINARY, item_id COLLATE BINARY LIMIT ?7`

func querySearchItems(ctx context.Context, tx *sqlx.Tx, all bool, assetIDs, collectionIDs []string, query string, limit int) ([]SearchResult, error) {
	assetJSON, err := json.Marshal(assetIDs)
	if err != nil {
		return nil, err
	}
	collectionJSON, err := json.Marshal(collectionIDs)
	if err != nil {
		return nil, err
	}
	// SQLite lower() handles ASCII. Match Unicode queries with Go's case normalization.
	unicodeQuery := utf8.RuneCountInString(query) != len(query)
	sqlLimit := limit
	if unicodeQuery {
		sqlLimit = -1
	}
	var matches []SearchResult
	// Explicit SQLite parameters keep the query text bound, including literal wildcard characters.

	if err = tx.SelectContext(ctx, &matches, searchItemSQL, query, all, string(assetJSON), all, string(collectionJSON), unicodeQuery, sqlLimit); err != nil {
		return nil, err
	}
	if unicodeQuery {
		filtered := matches[:0]
		for _, item := range matches {
			if rank, matched := searchRank(query, item.Name, item.Name+item.Extension, item.Path); matched {
				item.Rank = rank
				filtered = append(filtered, item)
			}
		}
		matches = filtered
		sortSearchResults(matches)
		if len(matches) > limit {
			matches = matches[:limit]
		}
	}
	return matches, nil
}

func searchRank(query string, values ...string) (int, bool) {
	rank := 3
	for _, value := range values {
		value = strings.ToLower(value)
		switch {
		case value == query:
			rank = 0
		case strings.HasPrefix(value, query):
			rank = min(rank, 1)
		case strings.Contains(value, query):
			rank = min(rank, 2)
		}
	}
	return rank, rank < 3
}

func sortSearchResults(results []SearchResult) {
	sort.Slice(results, func(i, j int) bool {
		a, b := results[i], results[j]
		if a.Rank != b.Rank {
			return a.Rank < b.Rank
		}
		for _, pair := range [][2]string{{a.Name, b.Name}, {a.Path, b.Path}, {a.ItemType, b.ItemType},
			{a.ID, b.ID}, {a.StudioName, b.StudioName}, {a.ProjectName, b.ProjectName}, {a.ProjectURI, b.ProjectURI}} {
			if pair[0] != pair[1] {
				return pair[0] < pair[1]
			}
		}
		return false
	})
}
