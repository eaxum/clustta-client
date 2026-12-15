package sync_service

import (
	"clustta/internal/repository"
	"clustta/internal/utils"
	"fmt"

	"github.com/jmoiron/sqlx"
)

type SyncOptions struct {
	OnlyLatestCheckpoints bool `json:"only_latest_checkpoints"`
	AssetDependencies     bool `json:"asset_dependencies"`
	Assets                bool `json:"assets"`
	Resources             bool `json:"resources"`
	Templates             bool `json:"templates"`
	Force                 bool `json:"force"`
}

var ProjectTables = []string{
	"role", "user", "status", "tag",
	"asset_type", "asset", "dependency_type", "asset_dependency", "collection_dependency",
	"collection_type", "collection", "collection_assignee", "template",
	"workflow", "workflow_link", "workflow_collection", "workflow_asset",
	"asset_checkpoint_tag", "asset_tag", "asset_checkpoint", "tomb",
	"integration_project", "integration_collection_mapping", "integration_asset_mapping",
}

// PreserveLocalVersionedDependencyChanges keeps unsupported remote fields pending.
func PreserveLocalVersionedDependencyChanges(tx *sqlx.Tx) error {
	if _, err := tx.Exec("UPDATE asset_checkpoint_tag SET synced = 0"); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE tomb SET synced = 0 WHERE table_name = 'asset_checkpoint_tag'"); err != nil {
		return err
	}
	_, err := tx.Exec(`
		UPDATE asset_dependency SET synced = 0
		WHERE resolution_mode != 'floating'
		OR checkpoint_id IS NOT NULL
		OR asset_checkpoint_tag_id IS NOT NULL
	`)
	return err
}

func clearTables(tx *sqlx.Tx, tables []string) error {
	for _, table := range tables {
		query := "DELETE FROM " + table
		_, err := tx.Exec(query)
		if err != nil {
			return err
		}
	}
	return nil
}

func dropTables(tx *sqlx.Tx, tables []string) error {
	for _, table := range tables {
		query := "DROP TABLE IF EXISTS " + table
		_, err := tx.Exec(query)
		if err != nil {
			return fmt.Errorf("failed to drop table %s: %w", table, err)
		}
	}
	return nil
}

func ClearLocalData(tx *sqlx.Tx) error {
	// Clear the tables
	err := clearTables(tx, ProjectTables)
	if err != nil {
		return err
	}
	return nil
}

// clearLocalDataKeepingCheckpointVersions drops the local project data like
// ClearLocalDataDrop, but first carries the local checkpoint version numbers
// into data.AssetCheckpoints (updated in place): a pre-2.4 remote sends none,
// and renumbering would change numbers users have already seen. Checkpoints
// without a local number are numbered after the carried ones.
func clearLocalDataKeepingCheckpointVersions(tx *sqlx.Tx, data *ProjectData) error {
	carriedVersions, err := repository.SnapshotCheckpointVersions(tx, "")
	if err != nil {
		return err
	}
	if err = ClearLocalDataDrop(tx); err != nil {
		return err
	}
	return repository.AssignMissingCheckpointVersions(tx, data.AssetCheckpoints, carriedVersions)
}

func ClearLocalDataDrop(tx *sqlx.Tx) error {
	// Clear the tables
	err := dropTables(tx, ProjectTables)
	if err != nil {
		return err
	}

	err = utils.CreateSchemaTx(tx, repository.ProjectSchema)
	if err != nil {
		return err
	}

	return nil
}
