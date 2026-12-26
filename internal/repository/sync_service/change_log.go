package sync_service

import (
	"clustta/internal/repository"
	"clustta/internal/repository/models"
	"clustta/internal/utils"
	"database/sql"
	"fmt"
	"slices"

	"github.com/jmoiron/sqlx"
)

// ChangeChild represents a nested sub-change belonging to a parent asset or collection.
type ChangeChild struct {
	ID             string `json:"id"`
	ParentID       string `json:"parent_id"`
	RefID          string `json:"ref_id,omitempty"`
	Source         string `json:"source"`
	Description    string `json:"description"`
	ChangeType     string `json:"change_type"`
	ResolutionMode string `json:"resolution_mode,omitempty"`
}

// ChangeSummaryItem represents a single unsynced change for the changelog UI.
type ChangeSummaryItem struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	Icon       string        `json:"icon,omitempty"`
	Extension  string        `json:"extension,omitempty"`
	Source     string        `json:"source"`
	ChangeType string        `json:"change_type"`
	Mtime      int           `json:"mtime"`
	Children   []ChangeChild `json:"children,omitempty"`
}

// ChangeSummary groups all pending changes by category for frontend display.
type ChangeSummary struct {
	Assets      []ChangeSummaryItem `json:"assets"`
	Collections []ChangeSummaryItem `json:"collections"`
	Other       []ChangeSummaryItem `json:"other"`
	TotalCount  int                 `json:"total_count"`
}

// changeSummaryRow is used internally for scanning asset/collection queries that include created_at.
type changeSummaryRow struct {
	ID        string `db:"id"`
	Name      string `db:"name"`
	Icon      string `db:"icon"`
	Extension string `db:"extension"`
	Source    string `db:"source"`
	Mtime     int    `db:"mtime"`
	CreatedAt string `db:"created_at"`
	Trashed   bool   `db:"trashed"`
}

// childRow is used internally for scanning child table queries.
type childRow struct {
	ID             string `db:"id"`
	ParentID       string `db:"parent_id"`
	RefID          string `db:"ref_id"`
	Source         string `db:"source"`
	Description    string `db:"description"`
	Trashed        bool   `db:"trashed"`
	ResolutionMode string `db:"resolution_mode"`
}

// classifyChangeType returns "deleted" if trashed, "new" if created after last sync, otherwise "modified".
func classifyChangeType(trashed bool, createdAt string, lastSyncTime int64) string {
	if trashed {
		return "deleted"
	}
	createdEpoch, err := utils.RFC3339ToEpoch(createdAt)
	if err != nil {
		return "modified"
	}
	if createdEpoch > lastSyncTime {
		return "new"
	}
	return "modified"
}

// classifyCheckpointChangeType returns "deleted" if trashed, otherwise "added".
func classifyCheckpointChangeType(trashed bool) string {
	if trashed {
		return "deleted"
	}
	return "added"
}

// lookupAssetInfo returns the name, type icon, and extension for an asset by ID.
func lookupAssetInfo(tx *sqlx.Tx, assetID string) (string, string, string) {
	var info struct {
		Name      string `db:"name"`
		Icon      string `db:"icon"`
		Extension string `db:"extension"`
	}
	err := tx.Get(&info,
		`SELECT a.name, COALESCE(at.icon, '') AS icon, a.extension
		 FROM asset a LEFT JOIN asset_type at ON a.asset_type_id = at.id WHERE a.id = ?`, assetID)
	if err != nil {
		return assetID, "", ""
	}
	return info.Name, info.Icon, info.Extension
}

// lookupCollectionInfo returns the name and type icon for a collection by ID.
func lookupCollectionInfo(tx *sqlx.Tx, collectionID string) (string, string) {
	var info struct {
		Name string `db:"name"`
		Icon string `db:"icon"`
	}
	err := tx.Get(&info,
		`SELECT c.name, COALESCE(ct.icon, '') AS icon
		 FROM collection c LEFT JOIN collection_type ct ON c.collection_type_id = ct.id WHERE c.id = ?`, collectionID)
	if err != nil {
		return collectionID, ""
	}
	return info.Name, info.Icon
}

// LoadChangeSummary returns a lightweight summary of all unsynced rows grouped by category.
// Asset and collection children (checkpoints, dependencies, tags, assignees) are nested
// under their parent item. "Other" includes project-level records.
func LoadChangeSummary(tx *sqlx.Tx) (ChangeSummary, error) {
	summary := ChangeSummary{}

	// Get last sync time to distinguish new vs modified items
	lastSyncTime, err := utils.GetLastSyncTime(tx)
	if err != nil {
		lastSyncTime = 0
	}

	// --- Assets ---
	assetRows := []changeSummaryRow{}
	err = tx.Select(&assetRows,
		`SELECT a.id, a.name, COALESCE(at.icon, '') AS icon, a.extension, 'asset' AS source, a.mtime, a.created_at, a.trashed
		 FROM asset a LEFT JOIN asset_type at ON a.asset_type_id = at.id WHERE a.synced = 0`)
	if err != nil && err != sql.ErrNoRows {
		return summary, err
	}
	assetMap := make(map[string]*ChangeSummaryItem, len(assetRows))
	for _, row := range assetRows {
		item := ChangeSummaryItem{
			ID: row.ID, Name: row.Name, Icon: row.Icon, Extension: row.Extension, Source: row.Source, Mtime: row.Mtime,
			ChangeType: classifyChangeType(row.Trashed, row.CreatedAt, lastSyncTime),
		}
		assetMap[row.ID] = &item
	}

	// Batch-query all asset child tables and attach to parents
	// Checkpoints (have trashed field)
	checkpointRows := []childRow{}
	err = tx.Select(&checkpointRows,
		`SELECT ac.id, ac.asset_id AS parent_id, '' AS ref_id, 'asset_checkpoint' AS source, ac.created_at AS description, ac.trashed
		 FROM asset_checkpoint ac WHERE ac.synced = 0`)
	if err != nil && err != sql.ErrNoRows {
		return summary, err
	}
	for _, row := range checkpointRows {
		child := ChangeChild{
			ID: row.ID, ParentID: row.ParentID, Source: row.Source,
			Description: row.Description,
			ChangeType:  classifyCheckpointChangeType(row.Trashed),
		}
		if parent, ok := assetMap[row.ParentID]; ok {
			parent.Children = append(parent.Children, child)
		} else {
			name, icon, ext := lookupAssetInfo(tx, row.ParentID)
			container := &ChangeSummaryItem{
				ID: row.ParentID, Name: name, Icon: icon, Extension: ext, Source: "asset",
				ChangeType: "modified",
				Children:   []ChangeChild{child},
			}
			assetMap[row.ParentID] = container
		}
	}

	// Dependencies and tags (no trashed field — live rows are "added")
	depQueries := []string{
		`SELECT ad.id, ad.asset_id AS parent_id, ad.dependency_id AS ref_id, 'asset_dependency' AS source,
		 COALESCE(a2.name, ad.dependency_id) || CASE ad.resolution_mode
			WHEN 'pinned' THEN ' - Pinned ' || COALESCE(NULLIF(ac.comment, ''), ac.created_at, ad.checkpoint_id)
			WHEN 'tagged' THEN ' - ' || COALESCE(t.name, 'Missing tag')
			ELSE ' - Latest'
		 END AS description, 0 AS trashed, ad.resolution_mode
		 FROM asset_dependency ad
		 LEFT JOIN asset a2 ON ad.dependency_id = a2.id
		 LEFT JOIN asset_checkpoint ac ON ad.checkpoint_id = ac.id
		 LEFT JOIN asset_checkpoint_tag act ON ad.asset_checkpoint_tag_id = act.id
		 LEFT JOIN tag t ON act.tag_id = t.id
		 WHERE ad.synced = 0`,
		`SELECT act.id, act.asset_id AS parent_id, act.tag_id AS ref_id, 'asset_checkpoint_tag' AS source,
		 COALESCE(t.name, act.tag_id) || ' on ' || COALESCE(NULLIF(ac.comment, ''), ac.created_at, act.checkpoint_id) AS description,
		 0 AS trashed, '' AS resolution_mode
		 FROM asset_checkpoint_tag act
		 LEFT JOIN tag t ON act.tag_id = t.id
		 LEFT JOIN asset_checkpoint ac ON act.checkpoint_id = ac.id
		 WHERE act.synced = 0`,
		`SELECT at2.id, at2.asset_id AS parent_id, at2.tag_id AS ref_id, 'asset_tag' AS source,
		 COALESCE(t.name, at2.tag_id) AS description, 0 AS trashed, '' AS resolution_mode
		 FROM asset_tag at2 LEFT JOIN tag t ON at2.tag_id = t.id
		 WHERE at2.synced = 0 AND NOT EXISTS (
			SELECT 1 FROM asset_checkpoint_tag act
			WHERE act.asset_id = at2.asset_id AND act.tag_id = at2.tag_id AND act.synced = 0
		 )`,
		`SELECT cd.id, cd.asset_id AS parent_id, cd.dependency_id AS ref_id, 'collection_dependency' AS source,
		 COALESCE(c2.name, cd.dependency_id) AS description, 0 AS trashed, '' AS resolution_mode
		 FROM collection_dependency cd LEFT JOIN collection c2 ON cd.dependency_id = c2.id WHERE cd.synced = 0`,
	}
	for _, q := range depQueries {
		rows := []childRow{}
		err = tx.Select(&rows, q)
		if err != nil && err != sql.ErrNoRows {
			return summary, err
		}
		for _, row := range rows {
			child := ChangeChild{
				ID: row.ID, ParentID: row.ParentID, RefID: row.RefID, Source: row.Source,
				Description:    row.Description,
				ChangeType:     "added",
				ResolutionMode: row.ResolutionMode,
			}
			if row.Source == "asset_dependency" && row.ResolutionMode != "floating" {
				child.ChangeType = "modified"
			}
			if row.Source == "asset_checkpoint_tag" {
				child.ChangeType = "modified"
			}
			if parent, ok := assetMap[row.ParentID]; ok {
				parent.Children = append(parent.Children, child)
			} else {
				name, icon, ext := lookupAssetInfo(tx, row.ParentID)
				container := &ChangeSummaryItem{
					ID: row.ParentID, Name: name, Icon: icon, Extension: ext, Source: "asset",
					ChangeType: "modified",
					Children:   []ChangeChild{child},
				}
				assetMap[row.ParentID] = container
			}
		}
	}
	for _, item := range assetMap {
		summary.Assets = append(summary.Assets, *item)
	}

	// --- Collections ---
	collectionRows := []changeSummaryRow{}
	err = tx.Select(&collectionRows,
		`SELECT c.id, c.name, COALESCE(ct.icon, '') AS icon, '' AS extension, 'collection' AS source, c.mtime, c.created_at, c.trashed
		 FROM collection c LEFT JOIN collection_type ct ON c.collection_type_id = ct.id WHERE c.synced = 0`)
	if err != nil && err != sql.ErrNoRows {
		return summary, err
	}
	collectionMap := make(map[string]*ChangeSummaryItem, len(collectionRows))
	for _, row := range collectionRows {
		item := ChangeSummaryItem{
			ID: row.ID, Name: row.Name, Icon: row.Icon, Source: row.Source, Mtime: row.Mtime,
			ChangeType: classifyChangeType(row.Trashed, row.CreatedAt, lastSyncTime),
		}
		collectionMap[row.ID] = &item
	}

	// Batch-query all collection child tables and attach to parents
	collectionChildQueries := []string{
		`SELECT ca.id, ca.collection_id AS parent_id, ca.assignee_id AS ref_id, 'collection_assignee' AS source,
		 COALESCE(u.first_name || ' ' || u.last_name, ca.assignee_id) AS description, 0 AS trashed
		 FROM collection_assignee ca LEFT JOIN user u ON ca.assignee_id = u.id WHERE ca.synced = 0`,
	}
	for _, q := range collectionChildQueries {
		rows := []childRow{}
		err = tx.Select(&rows, q)
		if err != nil && err != sql.ErrNoRows {
			return summary, err
		}
		for _, row := range rows {
			child := ChangeChild{
				ID: row.ID, ParentID: row.ParentID, RefID: row.RefID, Source: row.Source,
				Description: row.Description,
				ChangeType:  "added",
			}
			if parent, ok := collectionMap[row.ParentID]; ok {
				parent.Children = append(parent.Children, child)
			} else {
				name, icon := lookupCollectionInfo(tx, row.ParentID)
				container := &ChangeSummaryItem{
					ID: row.ParentID, Name: name, Icon: icon, Source: "collection",
					ChangeType: "modified",
					Children:   []ChangeChild{child},
				}
				collectionMap[row.ParentID] = container
			}
		}
	}
	for _, item := range collectionMap {
		summary.Collections = append(summary.Collections, *item)
	}

	// --- Tombstones ---
	type tombRow struct {
		ID        string `db:"id"`
		TableName string `db:"table_name"`
		Mtime     int    `db:"mtime"`
	}
	tombItems := []tombRow{}
	err = tx.Select(&tombItems, "SELECT id, table_name, mtime FROM tomb WHERE synced = 0")
	if err != nil && err != sql.ErrNoRows {
		return summary, err
	}
	for _, tomb := range tombItems {
		switch tomb.TableName {
		case "asset":
			if _, ok := assetMap[tomb.ID]; !ok {
				summary.Assets = append(summary.Assets, ChangeSummaryItem{
					ID: tomb.ID, Name: tomb.ID, Source: "asset",
					ChangeType: "deleted", Mtime: tomb.Mtime,
				})
			}
		case "collection":
			if _, ok := collectionMap[tomb.ID]; !ok {
				summary.Collections = append(summary.Collections, ChangeSummaryItem{
					ID: tomb.ID, Name: tomb.ID, Source: "collection",
					ChangeType: "deleted", Mtime: tomb.Mtime,
				})
			}
		}
	}

	// --- Other: project-level records ---
	seenOther := map[string]bool{}
	addOther := func(item ChangeSummaryItem) {
		key := item.Source + "|" + item.ID
		if seenOther[key] {
			return
		}
		seenOther[key] = true
		summary.Other = append(summary.Other, item)
	}

	type templateRow struct {
		ID      string `db:"id"`
		Name    string `db:"name"`
		Mtime   int    `db:"mtime"`
		Trashed bool   `db:"trashed"`
	}
	templateRows := []templateRow{}
	err = tx.Select(&templateRows, "SELECT id, name, mtime, trashed FROM template WHERE synced = 0")
	if err != nil && err != sql.ErrNoRows {
		return summary, err
	}
	for _, row := range templateRows {
		changeType := "modified"
		if row.Trashed {
			changeType = "deleted"
		}
		addOther(ChangeSummaryItem{
			ID: row.ID, Name: row.Name, Source: "template",
			ChangeType: changeType, Mtime: row.Mtime,
		})
	}

	tagRows := []struct {
		ID    string `db:"id"`
		Name  string `db:"name"`
		Mtime int    `db:"mtime"`
	}{}
	err = tx.Select(&tagRows, `
		SELECT t.id, t.name, t.mtime FROM tag t
		WHERE t.synced = 0
		AND NOT EXISTS (
			SELECT 1 FROM asset_checkpoint_tag act WHERE act.tag_id = t.id AND act.synced = 0
		)
		AND NOT EXISTS (
			SELECT 1 FROM asset_tag at WHERE at.tag_id = t.id AND at.synced = 0
		)
	`)
	if err != nil && err != sql.ErrNoRows {
		return summary, err
	}
	for _, row := range tagRows {
		addOther(ChangeSummaryItem{
			ID: row.ID, Name: row.Name, Source: "tag",
			ChangeType: "modified", Mtime: row.Mtime,
		})
	}

	if err := loadOtherProjectChanges(tx, lastSyncTime, addOther); err != nil {
		return summary, err
	}

	// Tombstones for project-level and remaining tables.
	for _, tomb := range tombItems {
		switch tomb.TableName {
		case "asset", "collection":
			continue
		case "template":
			addOther(ChangeSummaryItem{
				ID: tomb.ID, Name: tomb.ID, Source: "template",
				ChangeType: "deleted", Mtime: tomb.Mtime,
			})
		default:
			addOther(ChangeSummaryItem{
				ID: tomb.ID, Name: tomb.TableName + " (" + tomb.ID + ")", Source: tomb.TableName,
				ChangeType: "deleted", Mtime: tomb.Mtime,
			})
		}
	}

	summary.TotalCount = len(summary.Assets) + len(summary.Collections) + len(summary.Other)
	return summary, nil
}

func configDisplayName(key string) string {
	switch key {
	case repository.ProjectScriptSettingsConfig:
		return "Project Script Settings"
	case repository.PreLaunchHooksConfig:
		return "DCC Pre-Launch Hooks"
	default:
		return key
	}
}

func loadOtherProjectChanges(tx *sqlx.Tx, lastSyncTime int64, addOther func(ChangeSummaryItem)) error {
	userRows := []struct {
		ID      string `db:"id"`
		Name    string `db:"name"`
		AddedAt string `db:"added_at"`
		Mtime   int    `db:"mtime"`
	}{}
	if err := tx.Select(&userRows, `
		SELECT id,
			COALESCE(NULLIF(TRIM(COALESCE(first_name, '') || ' ' || COALESCE(last_name, '')), ''), NULLIF(username, ''), NULLIF(email, ''), id) AS name,
			COALESCE(added_at, '') AS added_at,
			mtime
		FROM user WHERE synced = 0
	`); err != nil && err != sql.ErrNoRows {
		return err
	}
	for _, row := range userRows {
		changeType := "modified"
		if addedEpoch, err := utils.RFC3339ToEpoch(row.AddedAt); err == nil && addedEpoch > lastSyncTime {
			changeType = "new"
		}
		addOther(ChangeSummaryItem{
			ID: row.ID, Name: row.Name, Source: "user",
			ChangeType: changeType, Mtime: row.Mtime,
		})
	}

	simpleTables := []struct {
		table   string
		query   string
		hasIcon bool
	}{
		{"role", "SELECT id, name, '' AS icon, mtime FROM role WHERE synced = 0", false},
		{"status", "SELECT id, name, '' AS icon, mtime FROM status WHERE synced = 0", false},
		{"dependency_type", "SELECT id, name, '' AS icon, mtime FROM dependency_type WHERE synced = 0", false},
		{"asset_type", "SELECT id, name, icon, mtime FROM asset_type WHERE synced = 0", true},
		{"collection_type", "SELECT id, name, icon, mtime FROM collection_type WHERE synced = 0", true},
		{"workflow", "SELECT id, name, '' AS icon, mtime FROM workflow WHERE synced = 0", false},
		{"workflow_collection", "SELECT id, name, '' AS icon, mtime FROM workflow_collection WHERE synced = 0", false},
		{"workflow_asset", "SELECT id, name, '' AS icon, mtime FROM workflow_asset WHERE synced = 0", false},
		{"workflow_link", "SELECT id, name, '' AS icon, mtime FROM workflow_link WHERE synced = 0", false},
		{"integration_project", "SELECT id, COALESCE(NULLIF(external_project_name, ''), NULLIF(integration_id, ''), id) AS name, '' AS icon, mtime FROM integration_project WHERE synced = 0", false},
		{"integration_collection_mapping", "SELECT id, COALESCE(NULLIF(external_name, ''), id) AS name, '' AS icon, mtime FROM integration_collection_mapping WHERE synced = 0", false},
		{"integration_asset_mapping", "SELECT id, COALESCE(NULLIF(external_name, ''), id) AS name, '' AS icon, mtime FROM integration_asset_mapping WHERE synced = 0", false},
	}
	for _, spec := range simpleTables {
		rows := []struct {
			ID    string `db:"id"`
			Name  string `db:"name"`
			Icon  string `db:"icon"`
			Mtime int    `db:"mtime"`
		}{}
		if err := tx.Select(&rows, spec.query); err != nil && err != sql.ErrNoRows {
			return err
		}
		for _, row := range rows {
			item := ChangeSummaryItem{
				ID: row.ID, Name: row.Name, Source: spec.table,
				ChangeType: "modified", Mtime: row.Mtime,
			}
			if spec.hasIcon {
				item.Icon = row.Icon
			}
			addOther(item)
		}
	}

	configs, err := repository.GetSyncableProjectConfigs(tx, true)
	if err != nil {
		return err
	}
	for _, cfg := range configs {
		addOther(ChangeSummaryItem{
			ID: cfg.Name, Name: configDisplayName(cfg.Name), Source: "config",
			ChangeType: "modified", Mtime: int(cfg.Mtime),
		})
	}

	previewSynced, err := repository.IsProjectPreviewSynced(tx)
	if err != nil {
		return err
	}
	if !previewSynced {
		previewHash, err := repository.GetProjectPreviewHash(tx)
		if err != nil {
			return err
		}
		if previewHash != "" {
			addOther(ChangeSummaryItem{
				ID: "project_preview", Name: "Project Preview", Source: "config",
				ChangeType: "modified",
			})
		}
	}
	return nil
}

// DiscardAssetDependencyChange restores one dependency edge from the remote snapshot.
func DiscardAssetDependencyChange(tx *sqlx.Tx, serverData ProjectData, edgeID string) error {
	var remoteDependency *models.AssetDependency
	for index := range serverData.AssetDependencies {
		if serverData.AssetDependencies[index].Id == edgeID {
			remoteDependency = &serverData.AssetDependencies[index]
			break
		}
	}

	if remoteDependency == nil {
		if _, err := tx.Exec("DELETE FROM asset_dependency WHERE id = ?", edgeID); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM tomb WHERE id = ? AND table_name = 'asset_dependency'", edgeID)
		return err
	}

	resolutionMode := remoteDependency.ResolutionMode
	if resolutionMode == "" {
		resolutionMode = "floating"
	}
	checkpointID := remoteDependency.CheckpointId
	checkpointTagID := remoteDependency.AssetCheckpointTagId
	if resolutionMode == "floating" {
		checkpointID = nil
		checkpointTagID = nil
	}

	_, err := tx.Exec(`
		INSERT INTO asset_dependency (
			id, mtime, asset_id, dependency_id, dependency_type_id,
			resolution_mode, checkpoint_id, asset_checkpoint_tag_id, synced
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1)
		ON CONFLICT(id) DO UPDATE SET
			mtime = excluded.mtime,
			asset_id = excluded.asset_id,
			dependency_id = excluded.dependency_id,
			dependency_type_id = excluded.dependency_type_id,
			resolution_mode = excluded.resolution_mode,
			checkpoint_id = excluded.checkpoint_id,
			asset_checkpoint_tag_id = excluded.asset_checkpoint_tag_id,
			synced = 1
	`, remoteDependency.Id, remoteDependency.MTime, remoteDependency.AssetId,
		remoteDependency.DependencyId, remoteDependency.DependencyTypeId,
		resolutionMode, checkpointID, checkpointTagID)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE asset_dependency SET synced = 1 WHERE id = ?", edgeID); err != nil {
		return err
	}
	_, err = tx.Exec("DELETE FROM tomb WHERE id = ? AND table_name = 'asset_dependency'", edgeID)
	return err
}

// DiscardTagChange restores one project tag from the remote snapshot.
func DiscardTagChange(tx *sqlx.Tx, serverData ProjectData, tagID string) error {
	for _, remoteTag := range serverData.Tags {
		if remoteTag.Id != tagID {
			continue
		}
		_, err := tx.Exec(`
			INSERT INTO tag (id, mtime, name, synced) VALUES (?, ?, ?, 1)
			ON CONFLICT(id) DO UPDATE SET
				mtime = excluded.mtime, name = excluded.name, synced = 1
		`, remoteTag.Id, remoteTag.MTime, remoteTag.Name)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE tag SET synced = 1 WHERE id = ?", tagID); err != nil {
			return err
		}
		_, err = tx.Exec("DELETE FROM tomb WHERE id = ? AND table_name = 'tag'", tagID)
		return err
	}

	if err := repository.DeleteTag(tx, tagID); err != nil {
		return err
	}
	_, err := tx.Exec("DELETE FROM tomb WHERE id = ? AND table_name = 'tag'", tagID)
	return err
}

// DiscardAssetChanges reverts a single asset and its related rows to the server state.
// It deletes the local asset and related unsynced rows, then re-inserts from server data.
func DiscardAssetChanges(tx *sqlx.Tx, serverData ProjectData, assetId string) error {
	discardedRelationIDs := map[string][]string{}
	relationQueries := map[string]string{
		"asset_dependency":      "SELECT id FROM asset_dependency WHERE asset_id = ? OR dependency_id = ?",
		"collection_dependency": "SELECT id FROM collection_dependency WHERE asset_id = ?",
		"asset_checkpoint_tag":  "SELECT id FROM asset_checkpoint_tag WHERE asset_id = ?",
		"asset_tag":             "SELECT id FROM asset_tag WHERE asset_id = ?",
		"asset_checkpoint":      "SELECT id FROM asset_checkpoint WHERE asset_id = ?",
	}
	for table, query := range relationQueries {
		args := []interface{}{assetId}
		if table == "asset_dependency" {
			args = append(args, assetId)
		}
		ids := []string{}
		if err := tx.Select(&ids, query, args...); err != nil && err != sql.ErrNoRows {
			return err
		}
		discardedRelationIDs[table] = ids
	}

	carriedVersions, err := repository.SnapshotCheckpointVersions(tx, assetId)
	if err != nil {
		return err
	}

	// Delete local asset and related rows
	_, err = tx.Exec("DELETE FROM asset_dependency WHERE asset_id = ? OR dependency_id = ?", assetId, assetId)
	if err != nil {
		return err
	}
	_, err = tx.Exec("DELETE FROM collection_dependency WHERE asset_id = ?", assetId)
	if err != nil {
		return err
	}
	_, err = tx.Exec("DELETE FROM asset_checkpoint_tag WHERE asset_id = ?", assetId)
	if err != nil {
		return err
	}
	_, err = tx.Exec("DELETE FROM asset_tag WHERE asset_id = ?", assetId)
	if err != nil {
		return err
	}
	_, err = tx.Exec("DELETE FROM asset_checkpoint WHERE asset_id = ?", assetId)
	if err != nil {
		return err
	}
	_, err = tx.Exec("DELETE FROM asset WHERE id = ?", assetId)
	if err != nil {
		return err
	}
	_, err = tx.Exec("DELETE FROM tomb WHERE id = ? AND table_name = 'asset'", assetId)
	if err != nil {
		return err
	}

	// Re-insert from server data
	for _, asset := range serverData.Assets {
		if asset.Id == assetId {
			_, err = tx.Exec(`INSERT INTO asset (id, mtime, created_at, name, description, extension, is_resource, is_link, pointer, status_id, asset_type_id, collection_id, assignee_id, assigner_id, preview_id, trashed, synced) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)`,
				asset.Id, asset.MTime, asset.CreatedAt, asset.Name, asset.Description, asset.Extension, asset.IsResource, asset.IsLink, asset.Pointer, asset.StatusId, asset.AssetTypeId, asset.CollectionId, asset.AssigneeId, asset.AssignerId, asset.PreviewId, asset.Trashed)
			if err != nil {
				return err
			}
			break
		}
	}

	// Re-insert related checkpoints from server
	assetCheckpoints := []models.Checkpoint{}
	for _, cp := range serverData.AssetCheckpoints {
		if cp.AssetId == assetId {
			assetCheckpoints = append(assetCheckpoints, cp)
		}
	}
	if err = repository.AssignMissingCheckpointVersions(tx, assetCheckpoints, carriedVersions); err != nil {
		return err
	}
	for _, cp := range assetCheckpoints {
		_, err = tx.Exec(`INSERT OR IGNORE INTO asset_checkpoint (id, mtime, created_at, asset_id, xxhash_checksum, time_modified, file_size, comment, chunks, author_id, preview_id, group_id, trashed, source_checkpoint_id, version_number, synced) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)`,
			cp.Id, cp.MTime, cp.CreatedAt, cp.AssetId, cp.XXHashChecksum, cp.TimeModified, cp.FileSize, cp.Comment, cp.Chunks, cp.AuthorUID, cp.PreviewId, cp.GroupId, cp.Trashed, cp.SourceCheckpointId, cp.VersionNumber)
		if err != nil {
			return err
		}
	}

	// Re-insert related collection dependencies from server
	for _, dep := range serverData.CollectionDependencies {
		if dep.AssetId == assetId {
			_, err = tx.Exec(`INSERT OR IGNORE INTO collection_dependency (id, mtime, asset_id, dependency_id, dependency_type_id, synced) VALUES (?,?,?,?,?,1)`,
				dep.Id, dep.MTime, dep.AssetId, dep.DependencyId, dep.DependencyTypeId)
			if err != nil {
				return err
			}
		}
	}

	// Re-insert related asset tags from server
	for _, tt := range serverData.AssetTags {
		if tt.AssetId == assetId {
			_, err = tx.Exec(`INSERT OR IGNORE INTO asset_tag (id, mtime, asset_id, tag_id, synced) VALUES (?,?,?,?,1)`,
				tt.Id, tt.MTime, tt.AssetId, tt.TagId)
			if err != nil {
				return err
			}
		}
	}

	// Re-insert related checkpoint tag assignments from server.
	for _, checkpointTag := range serverData.AssetCheckpointTags {
		if checkpointTag.AssetId == assetId {
			_, err = tx.Exec(`INSERT OR IGNORE INTO asset_checkpoint_tag (id, mtime, asset_id, tag_id, checkpoint_id, synced) VALUES (?,?,?,?,?,1)`,
				checkpointTag.Id, checkpointTag.MTime, checkpointTag.AssetId, checkpointTag.TagId, checkpointTag.CheckpointId)
			if err != nil {
				return err
			}
		}
	}

	// Re-insert related asset dependencies after their checkpoint selectors exist.
	for _, dep := range serverData.AssetDependencies {
		if dep.AssetId == assetId || dep.DependencyId == assetId {
			resolutionMode := dep.ResolutionMode
			if resolutionMode == "" {
				resolutionMode = "floating"
			}
			_, err = tx.Exec(`INSERT OR IGNORE INTO asset_dependency (
				id, mtime, asset_id, dependency_id, dependency_type_id,
				resolution_mode, checkpoint_id, asset_checkpoint_tag_id, synced
			) VALUES (?,?,?,?,?,?,?,?,1)`, dep.Id, dep.MTime, dep.AssetId, dep.DependencyId,
				dep.DependencyTypeId, resolutionMode, dep.CheckpointId, dep.AssetCheckpointTagId)
			if err != nil {
				return err
			}
		}
	}

	return clearRelationTombs(tx, discardedRelationIDs)
}

func clearRelationTombs(tx *sqlx.Tx, relationIDs map[string][]string) error {
	for table, ids := range relationIDs {
		if len(ids) == 0 {
			continue
		}
		query, args, err := sqlx.In("DELETE FROM tomb WHERE table_name = ? AND id IN (?)", table, ids)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(tx.Rebind(query), args...); err != nil {
			return err
		}
	}
	return nil
}

// DiscardCollectionChanges reverts a single collection and its related rows to the server state.
func DiscardCollectionChanges(tx *sqlx.Tx, serverData ProjectData, collectionId string) error {
	// Delete local collection and related rows
	_, err := tx.Exec("DELETE FROM collection_assignee WHERE collection_id = ?", collectionId)
	if err != nil {
		return err
	}
	_, err = tx.Exec("DELETE FROM collection WHERE id = ?", collectionId)
	if err != nil {
		return err
	}
	_, err = tx.Exec("DELETE FROM tomb WHERE id = ? AND table_name = 'collection'", collectionId)
	if err != nil {
		return err
	}

	// Re-insert from server data
	for _, collection := range serverData.Collections {
		if collection.Id == collectionId {
			_, err = tx.Exec(`INSERT INTO collection (id, mtime, created_at, name, description, collection_type_id, parent_id, trashed, preview_id, is_shared, synced) VALUES (?,?,?,?,?,?,?,?,?,?,1)`,
				collection.Id, collection.MTime, collection.CreatedAt, collection.Name, collection.Description, collection.CollectionTypeId, collection.ParentId, collection.Trashed, collection.PreviewId, collection.IsShared)
			if err != nil {
				return err
			}
			break
		}
	}

	// Re-insert collection assignees from server
	for _, ea := range serverData.CollectionAssignees {
		if ea.CollectionId == collectionId {
			_, err = tx.Exec(`INSERT OR IGNORE INTO collection_assignee (id, mtime, collection_id, assignee_id, assigner_id, synced) VALUES (?,?,?,?,?,1)`,
				ea.Id, ea.MTime, ea.CollectionId, ea.AssigneeId, ea.AssignerId)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// DiscardAllChanges resets all unsynced rows to the server state using selective replacement.
// This is more efficient than ClearLocalDataDrop as it only touches dirty rows.
func DiscardAllChanges(tx *sqlx.Tx, serverData ProjectData) error {
	// Snapshot version numbers before any checkpoint row is deleted below.
	carriedVersions, err := repository.SnapshotCheckpointVersions(tx, "")
	if err != nil {
		return err
	}

	// Collect all unsynced asset IDs
	unsyncedAssetIds := []string{}
	err = tx.Select(&unsyncedAssetIds, "SELECT id FROM asset WHERE synced = 0")
	if err != nil && err != sql.ErrNoRows {
		return err
	}

	// Collect all unsynced collection IDs
	unsyncedCollectionIds := []string{}
	err = tx.Select(&unsyncedCollectionIds, "SELECT id FROM collection WHERE synced = 0")
	if err != nil && err != sql.ErrNoRows {
		return err
	}

	// Collect tomb IDs for assets and collections
	type tombRow struct {
		ID        string `db:"id"`
		TableName string `db:"table_name"`
	}
	tombItems := []tombRow{}
	err = tx.Select(&tombItems, "SELECT id, table_name FROM tomb WHERE synced = 0")
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	for _, tomb := range tombItems {
		switch tomb.TableName {
		case "asset":
			unsyncedAssetIds = append(unsyncedAssetIds, tomb.ID)
		case "collection":
			unsyncedCollectionIds = append(unsyncedCollectionIds, tomb.ID)
		}
	}

	// Discard each asset
	for _, assetId := range unsyncedAssetIds {
		err = DiscardAssetChanges(tx, serverData, assetId)
		if err != nil {
			return err
		}
	}

	// Discard each collection
	for _, collectionId := range unsyncedCollectionIds {
		err = DiscardCollectionChanges(tx, serverData, collectionId)
		if err != nil {
			return err
		}
	}

	// Clear remaining unsynced rows in other tables by resetting to synced
	otherTables := []string{
		"integration_asset_mapping", "integration_collection_mapping", "integration_project",
		"collection_assignee", "asset_dependency", "collection_dependency",
		"asset_checkpoint_tag", "asset_checkpoint", "asset_tag", "user", "role", "status",
		"dependency_type", "asset_type", "collection_type",
		"template", "workflow", "workflow_link", "workflow_collection", "workflow_asset", "tag",
	}
	for _, table := range otherTables {
		_, err = tx.Exec("DELETE FROM " + table + " WHERE synced = 0")
		if err != nil {
			return err
		}
	}

	if err = discardSyncableConfigs(tx, serverData); err != nil {
		return err
	}

	// Clear all tombs
	_, err = tx.Exec("DELETE FROM tomb")
	if err != nil {
		return err
	}

	// Re-write all server data for other tables using WriteProjectData
	// The assets and collections are already handled above, so we write the rest
	err = writeOtherServerData(tx, serverData, carriedVersions)
	if err != nil {
		return err
	}

	return nil
}

func discardSyncableConfigs(tx *sqlx.Tx, serverData ProjectData) error {
	query, args, err := sqlx.In("DELETE FROM config WHERE name IN (?)", repository.SyncableProjectConfigNames)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(tx.Rebind(query), args...); err != nil {
		return err
	}
	if err := repository.ApplySyncableProjectConfigs(tx, serverData.ProjectConfigs); err != nil {
		return err
	}
	if serverData.ProjectPreview != "" {
		_, err = tx.Exec(`
			INSERT INTO config (name, value, mtime, synced) VALUES ('project_preview', ?, ?, 1)
			ON CONFLICT(name) DO UPDATE SET value = excluded.value, mtime = excluded.mtime, synced = 1
		`, serverData.ProjectPreview, utils.GetEpochTime())
		return err
	}
	_, err = tx.Exec("DELETE FROM config WHERE name = 'project_preview' AND synced = 0")
	return err
}

// writeOtherServerData inserts non-asset/collection server data for tables cleared during discard.
// carriedVersions holds the local checkpoint version numbers from before the discard.
func writeOtherServerData(tx *sqlx.Tx, data ProjectData, carriedVersions map[string]int64) error {
	for _, user := range data.Users {
		_, err := tx.Exec(`INSERT OR IGNORE INTO user (id, mtime, added_at, first_name, last_name, username, email, photo, role_id, synced) VALUES (?,?,?,?,?,?,?,?,?,1)`,
			user.Id, user.MTime, user.AddedAt, user.FirstName, user.LastName, user.Username, user.Email, user.Photo, user.RoleId)
		if err != nil {
			return err
		}
	}
	for _, role := range data.Roles {
		_, err := tx.NamedExec(`
			INSERT OR IGNORE INTO role (
				id, name, mtime, view_collection, create_collection, update_collection,
				delete_collection, view_asset, create_asset, update_asset, delete_asset,
				view_template, create_template, update_template, delete_template,
				view_checkpoint, create_checkpoint, delete_checkpoint, pull_chunk,
				assign_asset, unassign_asset, add_user, remove_user, change_role,
				change_status, set_done_asset, set_retake_asset, view_done_asset,
				manage_dependencies, manage_share_links, manage_collection_types,
				manage_asset_types, manage_dependency_types, manage_statuses,
				manage_tags, manage_workflows, manage_integrations,
				manage_project_settings, manage_roles, project_wide_scope, purge_trash, synced
			) VALUES (
				:id, :name, :mtime, :view_collection, :create_collection, :update_collection,
				:delete_collection, :view_asset, :create_asset, :update_asset, :delete_asset,
				:view_template, :create_template, :update_template, :delete_template,
				:view_checkpoint, :create_checkpoint, :delete_checkpoint, :pull_chunk,
				:assign_asset, :unassign_asset, :add_user, :remove_user, :change_role,
				:change_status, :set_done_asset, :set_retake_asset, :view_done_asset,
				:manage_dependencies, :manage_share_links, :manage_collection_types,
				:manage_asset_types, :manage_dependency_types, :manage_statuses,
				:manage_tags, :manage_workflows, :manage_integrations,
				:manage_project_settings, :manage_roles, :project_wide_scope, :purge_trash, 1
			)`, role)
		if err != nil {
			return err
		}
	}
	for _, status := range data.Statuses {
		_, err := tx.Exec(`INSERT OR IGNORE INTO status (id, mtime, name, short_name, color, synced) VALUES (?,?,?,?,?,1)`,
			status.Id, status.MTime, status.Name, status.ShortName, status.Color)
		if err != nil {
			return err
		}
	}
	for _, tag := range data.Tags {
		_, err := tx.Exec(`INSERT OR IGNORE INTO tag (id, mtime, name, synced) VALUES (?,?,?,1)`,
			tag.Id, tag.MTime, tag.Name)
		if err != nil {
			return err
		}
	}
	for _, tt := range data.AssetTags {
		_, err := tx.Exec(`INSERT OR IGNORE INTO asset_tag (id, mtime, asset_id, tag_id, synced) VALUES (?,?,?,?,1)`,
			tt.Id, tt.MTime, tt.AssetId, tt.TagId)
		if err != nil {
			return err
		}
	}
	for _, dt := range data.DependencyTypes {
		_, err := tx.Exec(`INSERT OR IGNORE INTO dependency_type (id, mtime, name, synced) VALUES (?,?,?,1)`,
			dt.Id, dt.MTime, dt.Name)
		if err != nil {
			return err
		}
	}
	for _, et := range data.CollectionTypes {
		_, err := tx.Exec(`INSERT OR IGNORE INTO collection_type (id, mtime, name, icon, synced) VALUES (?,?,?,?,1)`,
			et.Id, et.MTime, et.Name, et.Icon)
		if err != nil {
			return err
		}
	}
	for _, tt := range data.AssetTypes {
		_, err := tx.Exec(`INSERT OR IGNORE INTO asset_type (id, mtime, name, icon, synced) VALUES (?,?,?,?,1)`,
			tt.Id, tt.MTime, tt.Name, tt.Icon)
		if err != nil {
			return err
		}
	}
	for _, ea := range data.CollectionAssignees {
		_, err := tx.Exec(`INSERT OR IGNORE INTO collection_assignee (id, mtime, collection_id, assignee_id, assigner_id, synced) VALUES (?,?,?,?,?,1)`,
			ea.Id, ea.MTime, ea.CollectionId, ea.AssigneeId, ea.AssignerId)
		if err != nil {
			return err
		}
	}
	for _, dep := range data.CollectionDependencies {
		_, err := tx.Exec(`INSERT OR IGNORE INTO collection_dependency (id, mtime, asset_id, dependency_id, dependency_type_id, synced) VALUES (?,?,?,?,?,1)`,
			dep.Id, dep.MTime, dep.AssetId, dep.DependencyId, dep.DependencyTypeId)
		if err != nil {
			return err
		}
	}
	checkpoints := append([]models.Checkpoint(nil), data.AssetCheckpoints...)
	if err := repository.AssignMissingCheckpointVersions(tx, checkpoints, carriedVersions); err != nil {
		return err
	}
	for i, cp := range checkpoints {
		_, err := tx.Exec(`INSERT OR IGNORE INTO asset_checkpoint (id, mtime, created_at, asset_id, xxhash_checksum, time_modified, file_size, comment, chunks, author_id, preview_id, group_id, trashed, source_checkpoint_id, version_number, synced) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)`,
			cp.Id, cp.MTime, cp.CreatedAt, cp.AssetId, cp.XXHashChecksum, cp.TimeModified, cp.FileSize, cp.Comment, cp.Chunks, cp.AuthorUID, cp.PreviewId, cp.GroupId, cp.Trashed, cp.SourceCheckpointId, cp.VersionNumber)
		if err != nil {
			return err
		}
		// Synced rows survive the discard and are skipped by the insert above;
		// adopt the server's number for them, as SaveCheckpoints does for replicas.
		if serverVersion := data.AssetCheckpoints[i].VersionNumber; serverVersion > 0 {
			if _, err := tx.Exec(`
				UPDATE asset_checkpoint SET version_number = ? WHERE id = ? AND version_number != ?
			`, serverVersion, cp.Id, serverVersion); err != nil {
				return err
			}
		}
	}
	for _, checkpointTag := range data.AssetCheckpointTags {
		_, err := tx.Exec(`INSERT OR IGNORE INTO asset_checkpoint_tag (id, mtime, asset_id, tag_id, checkpoint_id, synced) VALUES (?,?,?,?,?,1)`,
			checkpointTag.Id, checkpointTag.MTime, checkpointTag.AssetId, checkpointTag.TagId, checkpointTag.CheckpointId)
		if err != nil {
			return err
		}
	}
	for _, dep := range data.AssetDependencies {
		resolutionMode := dep.ResolutionMode
		if resolutionMode == "" {
			resolutionMode = "floating"
		}
		_, err := tx.Exec(`INSERT OR IGNORE INTO asset_dependency (
			id, mtime, asset_id, dependency_id, dependency_type_id,
			resolution_mode, checkpoint_id, asset_checkpoint_tag_id, synced
		) VALUES (?,?,?,?,?,?,?,?,1)`, dep.Id, dep.MTime, dep.AssetId, dep.DependencyId,
			dep.DependencyTypeId, resolutionMode, dep.CheckpointId, dep.AssetCheckpointTagId)
		if err != nil {
			return err
		}
	}
	for _, tmpl := range data.Templates {
		_, err := tx.Exec(`INSERT OR IGNORE INTO template (id, mtime, name, extension, xxhash_checksum, file_size, chunks, trashed, synced) VALUES (?,?,?,?,?,?,?,?,1)`,
			tmpl.Id, tmpl.MTime, tmpl.Name, tmpl.Extension, tmpl.XxhashChecksum, tmpl.FileSize, tmpl.Chunks, tmpl.Trashed)
		if err != nil {
			return err
		}
	}
	for _, wf := range data.Workflows {
		_, err := tx.Exec(`INSERT OR IGNORE INTO workflow (id, name, mtime, synced) VALUES (?,?,?,1)`,
			wf.Id, wf.Name, wf.MTime)
		if err != nil {
			return err
		}
	}
	for _, wfl := range data.WorkflowLinks {
		_, err := tx.Exec(`INSERT OR IGNORE INTO workflow_link (id, name, collection_type_id, workflow_id, linked_workflow_id, mtime, synced) VALUES (?,?,?,?,?,?,1)`,
			wfl.Id, wfl.Name, wfl.CollectionTypeId, wfl.WorkflowId, wfl.LinkedWorkflowId, wfl.MTime)
		if err != nil {
			return err
		}
	}
	for _, wfe := range data.WorkflowCollections {
		_, err := tx.Exec(`INSERT OR IGNORE INTO workflow_collection (id, name, workflow_id, collection_type_id, mtime, synced) VALUES (?,?,?,?,?,1)`,
			wfe.Id, wfe.Name, wfe.WorkflowId, wfe.CollectionTypeId, wfe.MTime)
		if err != nil {
			return err
		}
	}
	for _, wft := range data.WorkflowAssets {
		_, err := tx.Exec(`INSERT OR IGNORE INTO workflow_asset (id, name, workflow_id, asset_type_id, is_resource, template_id, pointer, is_link, mtime, synced) VALUES (?,?,?,?,?,?,?,?,?,1)`,
			wft.Id, wft.Name, wft.WorkflowId, wft.AssetTypeId, wft.IsResource, wft.TemplateId, wft.Pointer, wft.IsLink, wft.MTime)
		if err != nil {
			return err
		}
	}
	for _, ip := range data.IntegrationProjects {
		_, err := tx.Exec(`INSERT OR IGNORE INTO integration_project (
			id, mtime, integration_id, external_project_id, external_project_name,
			api_url, sync_options, linked_by_user_id, linked_at, enabled, synced
		) VALUES (?,?,?,?,?,?,?,?,?,?,1)`,
			ip.Id, ip.MTime, ip.IntegrationId, ip.ExternalProjectId, ip.ExternalProjectName,
			ip.ApiUrl, ip.SyncOptions, ip.LinkedByUserId, ip.LinkedAt, ip.Enabled)
		if err != nil {
			return err
		}
	}
	for _, icm := range data.IntegrationCollectionMappings {
		_, err := tx.Exec(`INSERT OR IGNORE INTO integration_collection_mapping (
			id, mtime, integration_id, external_id, external_type, external_name,
			external_parent_id, external_path, external_metadata, collection_id, synced_at, synced
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,1)`,
			icm.Id, icm.MTime, icm.IntegrationId, icm.ExternalId, icm.ExternalType, icm.ExternalName,
			icm.ExternalParentId, icm.ExternalPath, icm.ExternalMetadata, icm.CollectionId, icm.SyncedAt)
		if err != nil {
			return err
		}
	}
	for _, iam := range data.IntegrationAssetMappings {
		_, err := tx.Exec(`INSERT OR IGNORE INTO integration_asset_mapping (
			id, mtime, integration_id, external_id, external_name, external_parent_id,
			external_type, external_status, external_assignees, external_metadata,
			asset_id, last_pushed_checkpoint_id, synced_at, synced
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,1)`,
			iam.Id, iam.MTime, iam.IntegrationId, iam.ExternalId, iam.ExternalName, iam.ExternalParentId,
			iam.ExternalType, iam.ExternalStatus, iam.ExternalAssignees, iam.ExternalMetadata,
			iam.AssetId, iam.LastPushedCheckpointId, iam.SyncedAt)
		if err != nil {
			return err
		}
	}
	return nil
}

// DiscardSingleItem reverts one row or syncable config key using a fetched server snapshot.
func DiscardSingleItem(tx *sqlx.Tx, serverData ProjectData, scope, id string) error {
	switch scope {
	case "asset":
		return DiscardAssetChanges(tx, serverData, id)
	case "collection":
		return DiscardCollectionChanges(tx, serverData, id)
	case "asset_dependency":
		return DiscardAssetDependencyChange(tx, serverData, id)
	case "tag":
		return DiscardTagChange(tx, serverData, id)
	case "config":
		return discardSingleConfigItem(tx, serverData, id)
	}

	filtered, ok := filterSingleItemData(serverData, scope, id)
	if !ok {
		return fmt.Errorf("unsupported discard scope: %s", scope)
	}
	if _, err := tx.Exec("DELETE FROM "+scope+" WHERE id = ?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM tomb WHERE id = ? AND table_name = ?", id, scope); err != nil {
		return err
	}
	return writeOtherServerData(tx, filtered, nil)
}

func discardSingleConfigItem(tx *sqlx.Tx, serverData ProjectData, key string) error {
	if key == "project_preview" {
		if serverData.ProjectPreview == "" {
			_, err := tx.Exec("DELETE FROM config WHERE name = 'project_preview'")
			return err
		}
		_, err := tx.Exec(`
			INSERT INTO config (name, value, mtime, synced) VALUES ('project_preview', ?, ?, 1)
			ON CONFLICT(name) DO UPDATE SET value = excluded.value, mtime = excluded.mtime, synced = 1
		`, serverData.ProjectPreview, utils.GetEpochTime())
		return err
	}
	if !slices.Contains(repository.SyncableProjectConfigNames, key) {
		return fmt.Errorf("unsupported config key: %s", key)
	}
	if _, err := tx.Exec("DELETE FROM config WHERE name = ?", key); err != nil {
		return err
	}
	for _, cfg := range serverData.ProjectConfigs {
		if cfg.Name == key {
			return repository.ApplySyncableProjectConfigs(tx, []repository.ProjectConfig{cfg})
		}
	}
	return nil
}

func filterSingleItemData(data ProjectData, scope, id string) (ProjectData, bool) {
	var out ProjectData
	switch scope {
	case "user":
		for _, v := range data.Users {
			if v.Id == id {
				out.Users = []models.User{v}
				break
			}
		}
	case "role":
		for _, v := range data.Roles {
			if v.Id == id {
				out.Roles = []models.Role{v}
				break
			}
		}
	case "status":
		for _, v := range data.Statuses {
			if v.Id == id {
				out.Statuses = []models.Status{v}
				break
			}
		}
	case "dependency_type":
		for _, v := range data.DependencyTypes {
			if v.Id == id {
				out.DependencyTypes = []models.DependencyType{v}
				break
			}
		}
	case "asset_type":
		for _, v := range data.AssetTypes {
			if v.Id == id {
				out.AssetTypes = []models.AssetType{v}
				break
			}
		}
	case "collection_type":
		for _, v := range data.CollectionTypes {
			if v.Id == id {
				out.CollectionTypes = []models.CollectionType{v}
				break
			}
		}
	case "template":
		for _, v := range data.Templates {
			if v.Id == id {
				out.Templates = []models.Template{v}
				break
			}
		}
	case "workflow":
		for _, v := range data.Workflows {
			if v.Id == id {
				out.Workflows = []models.Workflow{v}
				break
			}
		}
	case "workflow_collection":
		for _, v := range data.WorkflowCollections {
			if v.Id == id {
				out.WorkflowCollections = []models.WorkflowCollection{v}
				break
			}
		}
	case "workflow_asset":
		for _, v := range data.WorkflowAssets {
			if v.Id == id {
				out.WorkflowAssets = []models.WorkflowAsset{v}
				break
			}
		}
	case "workflow_link":
		for _, v := range data.WorkflowLinks {
			if v.Id == id {
				out.WorkflowLinks = []models.WorkflowLink{v}
				break
			}
		}
	case "integration_project":
		for _, v := range data.IntegrationProjects {
			if v.Id == id {
				out.IntegrationProjects = []models.IntegrationProject{v}
				break
			}
		}
	case "integration_collection_mapping":
		for _, v := range data.IntegrationCollectionMappings {
			if v.Id == id {
				out.IntegrationCollectionMappings = []models.IntegrationCollectionMapping{v}
				break
			}
		}
	case "integration_asset_mapping":
		for _, v := range data.IntegrationAssetMappings {
			if v.Id == id {
				out.IntegrationAssetMappings = []models.IntegrationAssetMapping{v}
				break
			}
		}
	case "collection_assignee":
		for _, v := range data.CollectionAssignees {
			if v.Id == id {
				out.CollectionAssignees = []models.CollectionAssignee{v}
				break
			}
		}
	case "collection_dependency":
		for _, v := range data.CollectionDependencies {
			if v.Id == id {
				out.CollectionDependencies = []models.CollectionDependency{v}
				break
			}
		}
	case "asset_tag":
		for _, v := range data.AssetTags {
			if v.Id == id {
				out.AssetTags = []models.AssetTag{v}
				break
			}
		}
	case "asset_checkpoint_tag":
		for _, v := range data.AssetCheckpointTags {
			if v.Id == id {
				out.AssetCheckpointTags = []models.AssetCheckpointTag{v}
				break
			}
		}
	case "asset_checkpoint":
		for _, v := range data.AssetCheckpoints {
			if v.Id == id {
				out.AssetCheckpoints = []models.Checkpoint{v}
				break
			}
		}
	default:
		return out, false
	}
	return out, true
}
