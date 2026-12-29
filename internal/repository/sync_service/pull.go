package sync_service

import (
	"clustta/internal/auth_service"
	"clustta/internal/chunk_service"
	"clustta/internal/repository"
	"clustta/internal/repository/migrations"
	"clustta/internal/repository/models"
	"clustta/internal/settings"
	"clustta/internal/utils"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// ErrProtectedLocalState is returned when PullData would need to wipe local
// data while deferred updates, conflicts, pending publishes, or unsynced rows exist.
var ErrProtectedLocalState = errors.New("protected local state prevents destructive pull")

// HasProtectedLocalState reports whether the local replica holds state that
// must be reconciled through the protected merge rather than overwritten.
func HasProtectedLocalState(tx *sqlx.Tx, userID string) (bool, error) {
	var hasReplicaState bool
	if err := tx.Get(&hasReplicaState, `
		SELECT EXISTS (SELECT 1 FROM replica_state WHERE account_id = ? AND (has_deferred_updates = 1 OR access_revoked = 1))
		    OR EXISTS (SELECT 1 FROM replica_conflict WHERE account_id = ?)
		    OR EXISTS (SELECT 1 FROM replica_pending_publish WHERE account_id = ?)
	`, userID, userID, userID); err != nil {
		return false, err
	}
	if hasReplicaState {
		return true, nil
	}
	return IsUnsynced(tx)
}

func PullData(ctx context.Context, projectPath, remoteUrl string, userId string, pullChunk bool, syncOptions SyncOptions, callback func(int, int, string, string)) error {
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}
	projectInfo, err := repository.GetProjectInfo(remoteUrl, user)
	if err != nil {
		return err
	}
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	syncToken, err := utils.GetProjectSyncToken(tx)
	if err != nil {
		return err
	}

	err = utils.SetIsClosed(tx, projectInfo.IsClosed)
	if err != nil {
		return err
	}
	err = utils.SetProjectIcon(tx, projectInfo.Icon)
	if err != nil {
		return err
	}
	err = utils.SetProjectIgnoreList(tx, projectInfo.IgnoreList)
	if err != nil {
		return err
	}

	isUpToDate := false

	if !syncOptions.Force && projectInfo.SyncToken != "" && projectInfo.SyncToken == syncToken {
		protected, err := HasProtectedLocalState(tx, userId)
		if err != nil {
			return err
		}
		if !protected {
			isUpToDate = true
		}
	}

	data := ProjectData{}
	if isUpToDate {
		data, err = LoadUserData(tx, userId)
		if err != nil {
			return err
		}
	} else {
		data, err = FetchData(remoteUrl, userId)
		if err != nil {
			return err
		}
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	userRole := models.Role{}
	userRoleId := ""
	for _, user := range data.Users {
		if user.Id == userId {
			userRoleId = user.RoleId
			break
		}
	}
	for _, role := range data.Roles {
		if role.Id == userRoleId {
			userRole = role
			break
		}
	}

	missingPreviews, err := CalculateMissingPreviews(tx, data)
	if err != nil {
		return err
	}

	if len(missingPreviews) > 0 {
		err = repository.PullPreviews(tx, remoteUrl, missingPreviews, callback)
		if err != nil {
			return err
		}
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	if !isUpToDate {
		protected, err := HasProtectedLocalState(tx, userId)
		if err != nil {
			return err
		}
		if protected {
			return ErrProtectedLocalState
		}
		err = repository.RecordPendingPathUpdates(tx, data.Collections, data.Assets, false)
		if err != nil {
			return err
		}

		err = clearLocalDataKeepingCheckpointVersions(tx, &data)
		if err != nil {
			return err
		}

		err = utils.SetProjectSyncToken(tx, projectInfo.SyncToken)
		if err != nil {
			return err
		}

		err = OverWriteProjectData(tx, data)
		if err != nil {
			return err
		}
		if err = repository.ReconcilePendingPathUpdates(tx); err != nil {
			return err
		}

		err = utils.SetLastSyncTime(tx, utils.GetEpochTime())
		if err != nil {
			return err
		}

		err = utils.SetTablesToSynced(tx, ProjectTables)
		if err != nil {
			return err
		}
	}

	missingChunks := []string{}
	allChunks := []string{}
	totalSize := 0
	if pullChunk && userRole.PullChunk {
		missingChunks, allChunks, totalSize, err = CalculateMissingChunks(tx, data, userId, syncOptions)
		if err != nil {
			return err
		}
	}

	err = tx.Commit()
	if err != nil {
		return err
	}

	if pullChunk && userRole.PullChunk {
		if len(missingChunks) > 0 {
			err = chunk_service.PullStreamChunks(ctx, projectPath, remoteUrl, missingChunks, allChunks, totalSize, callback)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func PullLatestCheckpoints(ctx context.Context, projectPath, remoteUrl string, userId string, callback func(int, int, string, string)) error {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return err
	}
	defer dbConn.Close()
	if ctx.Err() != nil {
		return ctx.Err()
	}

	tx, err := dbConn.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	data, err := LoadUserData(tx, userId)
	if err != nil {
		return err
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	syncOptions := SyncOptions{
		OnlyLatestCheckpoints: true,
		Assets:                true,
		AssetDependencies:     true,
		Resources:             true,
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	missingChunks, allChunks, totalSize, err := CalculateMissingChunks(tx, data, userId, syncOptions)
	if err != nil {
		return err
	}

	err = tx.Rollback()
	if err != nil {
		return err
	}

	if len(missingChunks) > 0 {
		err = chunk_service.PullStreamChunks(ctx, projectPath, remoteUrl, missingChunks, allChunks, totalSize, callback)
		if err != nil {
			return err
		}
	}
	return nil
}

func CloneProject(ctx context.Context, remoteProjectUri string, projectUri string, studioDisplayName, workingDir string, user auth_service.User, syncOptions SyncOptions, callback func(int, int, string, string)) error {
	return cloneProject(ctx, remoteProjectUri, projectUri, studioDisplayName, workingDir, user, true, syncOptions, callback)
}

// CloneProjectMetadataOnly clones project metadata without downloading file chunks.
func CloneProjectMetadataOnly(ctx context.Context, remoteProjectUri string, projectUri string, studioDisplayName, workingDir string, user auth_service.User, syncOptions SyncOptions, callback func(int, int, string, string)) error {
	return cloneProject(ctx, remoteProjectUri, projectUri, studioDisplayName, workingDir, user, false, syncOptions, callback)
}

func cloneProject(ctx context.Context, remoteProjectUri string, projectUri string, studioDisplayName, workingDir string, user auth_service.User, pullChunks bool, syncOptions SyncOptions, callback func(int, int, string, string)) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	projectInfo, err := repository.GetProjectInfo(remoteProjectUri, user)
	if err != nil {
		return err
	}
	db, err := utils.OpenDb(projectUri)
	if err != nil {
		return err
	}
	defer db.Close()

	// statements := strings.Split(projectSchema, ";")
	err = utils.CreateSchema(db, repository.ProjectSchema)
	if err != nil {
		return err
	}

	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec("INSERT INTO config (name, value, mtime) VALUES ('project_id', ?, ?)", projectInfo.Id, utils.GetEpochTime())
	if err != nil {
		tx.Rollback()
		return err
	}
	_, err = tx.Exec("INSERT INTO config (name, value, mtime) VALUES ('remote', ?, ?)", remoteProjectUri, utils.GetEpochTime())
	if err != nil {
		tx.Rollback()
		return err
	}
	err = utils.SetIsClosed(tx, projectInfo.IsClosed)
	if err != nil {
		return err
	}
	err = utils.SetProjectVersion(tx, migrations.LatestVersion)
	if err != nil {
		return err
	}
	err = utils.SetStudioName(tx, studioDisplayName)
	if err != nil {
		return err
	}

	if workingDir == "" {
		// Fallback to default location if no working directory specified
		defaultLocation, err := settings.GetDefaultLocation()
		if err != nil {
			return err
		}
		projectName := strings.TrimSuffix(filepath.Base(projectUri), filepath.Ext(projectUri))
		workingDir = filepath.Join(defaultLocation.Path, studioDisplayName, projectName)
	}

	err = utils.SetProjectWorkingDir(tx, workingDir)
	if err != nil {
		return err
	}

	err = tx.Commit()
	if err != nil {
		return err
	}

	err = PullData(ctx, projectUri, remoteProjectUri, user.Id, pullChunks, syncOptions, callback)
	if err != nil {
		return err
	}
	return nil
}

// GetStudioProjects retrieves all projects for a given studio, including both tracked (.clst) projects
// and untracked project folders. For Personal studios, it scans the projects directory and all configured
// working locations. For cloud studios, it fetches from the central server. For dedicated studios,
// it fetches the project list from the studio VM.
// These .clst files are located in the projects/shared projects directory
func GetUntrackedProjects(projectsDir string, trackedProjectNames map[string]bool, locationID string) ([]repository.ProjectInfo, error) {
	untrackedProjects := []repository.ProjectInfo{}

	// Read all entries in the projects directory
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		return untrackedProjects, err
	}

	// Iterate over directory entries
	for _, entry := range entries {
		// Only process directories, skip files
		if !entry.IsDir() {
			continue
		}

		// Skip hidden directories (starting with .)
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		// Check if this directory already has a corresponding .clst project
		if trackedProjectNames[entry.Name()] {
			continue
		}

		// Create minimal ProjectInfo for untracked project
		dirPath := filepath.Join(projectsDir, entry.Name())
		projectId := uuid.New().String()
		untrackedProject := repository.ProjectInfo{
			Id:               projectId,
			Name:             entry.Name(),
			WorkingDirectory: dirPath,
			LocationID:       locationID,
			IsTracked:        false,
			IsDownloaded:     false,
			Valid:            true,
		}

		untrackedProjects = append(untrackedProjects, untrackedProject)
	}

	return untrackedProjects, nil
}
