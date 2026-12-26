package services

import (
	"clustta/internal/auth_service"
	"clustta/internal/error_service"
	"clustta/internal/repository"
	"clustta/internal/repository/models"
	"clustta/internal/repository/sync_service"
	"clustta/internal/transfer"
	"clustta/internal/utils"
	"clustta/output"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type CheckpointService struct{}

type CodeCheckpointDocument struct {
	CheckpointID    string                 `json:"checkpoint_id"`
	Comment         string                 `json:"comment"`
	CreatedAt       string                 `json:"created_at"`
	Content         string                 `json:"content"`
	ContentIdentity string                 `json:"content_identity"`
	Classification  CodeFileClassification `json:"classification"`
}

// isImageFile checks whether a file path has an image extension.
func isImageFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".tiff", ".webp":
		return true
	}
	return false
}

// DeleteCheckpoint removes a checkpoint from the project.
// Returns an error if the deletion fails.
func (c *CheckpointService) DeleteCheckpoint(projectPath, checkpointId string) error {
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

	err = repository.DeleteCheckpoint(
		tx,
		checkpointId,
		true,
		true,
	)
	if err != nil {
		tx.Rollback()
		return err
	}
	tx.Commit()
	return nil
}

// RevertToCheckpoint reverts a asset to a specific checkpoint state.
// Downloads missing chunks if needed and supports cancellation.
func (c *CheckpointService) RevertToCheckpoint(projectPath, remoteUrl, assetId, checkpointId string) error {
	releaseTransfer, admissionErr := transfer.Exclusive(projectPath)
	if admissionErr != nil {
		return admissionErr
	}
	defer releaseTransfer()

	defer reset()

	ctx := getContext()
	if ctx.Err() != nil {
		return errors.New("operation cancelled before starting")
	}

	app := application.Get()
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}

	// Create buffered channels to prevent blocking
	errChan := make(chan error, 1)
	progressChan := make(chan output.ProgressReport, 10)

	// Start progress update goroutine
	go func() {
		for {
			select {
			case <-ctx.Done():
				return // Exit immediately on cancellation
			case progress, ok := <-progressChan:
				if !ok {
					return
				}
				if app != nil {
					app.Event.Emit("progress-update", progress)
				}
			}
		}
	}()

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

	// Initial progress
	select {
	case <-ctx.Done():
		return errors.New("operation cancelled")
	case progressChan <- output.ProgressReport{
		Title:      "Reverting Asset",
		Message:    "Preparing to Revert",
		Percentage: 0,
		Current:    1,
		Total:      2,
	}:
	}

	asset, err := repository.GetAsset(tx, assetId)
	if err != nil {
		return err
	}

	checkpoint, err := repository.GetCheckpoint(tx, checkpointId)
	if err != nil {
		return err
	}
	isMisssingChunks, err := checkpoint.HasMissingChunks(tx)
	if err != nil {
		return err
	}

	err = tx.Rollback()
	if err != nil {
		return err
	}

	if isMisssingChunks {
		callBack := func(current int, total int, message string, extraMessage string) {
			if ctx.Err() != nil {
				return
			}
			percentage := 0.0
			if total > 0 {
				percentage = float64(current) / float64(total) * 99
			}
			select {
			case <-ctx.Done():
				return
			case progressChan <- output.ProgressReport{
				Title:        "Downloading Checkpoint",
				Message:      message,
				Percentage:   percentage,
				Current:      1,
				Total:        1,
				ExtraMessage: extraMessage,
			}:
			default: // Skip progress update if channel is full
			}
		}

		go func() {
			err := sync_service.DownloadCheckpoint(ctx, projectPath, remoteUrl, checkpointId, user.Id, callBack)
			if ctx.Err() == nil { // Only send error if not cancelled
				errChan <- err
			}
		}()

		select {
		case err = <-errChan:
			if err != nil {
				if errors.Is(err, syscall.ECONNREFUSED) {
					return errors.New("download failed, connection refused")
				}
				return errors.New("download failed, check your connection")
			}
		case <-ctx.Done():
			close(progressChan) // Stop progress updates
			return errors.New("cancelled")
		}
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	tx, err = dbConn.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	callBack := func(current int, total int, message string, extraMessage string) {
		percentage := 0.0
		if total > 0 {
			percentage = float64(current) / float64(total) * 100
		}
		progress := output.ProgressReport{
			Title:      "Reverting Asset",
			Message:    asset.Name,
			Percentage: percentage,
			Current:    1,
			Total:      1,
		}
		if app != nil {
			app.Event.Emit("progress-update", progress)
		}
	}
	err = repository.RevertToCheckpoint(tx, checkpointId, asset.GetFilePath(), callBack)
	if err != nil {
		return err
	}
	if err = tx.Rollback(); err != nil {
		return err
	}
	if err = clearChunkCache(projectPath, dbConn); err != nil {
		return err
	}

	close(progressChan)
	progress := output.ProgressReport{
		Title:      "Reverting Asset",
		Message:    asset.Name,
		Percentage: 100,
		Current:    1,
		Total:      1,
	}
	if app != nil {
		app.Event.Emit("progress-update", progress)
	}
	return nil
}

// AddCheckpoint creates new checkpoints for multiple assets.
// Returns the created checkpoints or an error if the operation fails.
func (c *CheckpointService) AddCheckpoint(projectPath string, assetPaths, extensions []string, message, previewPath, groupId string, useAsThumbnail, sendToIntegration bool) ([]models.Checkpoint, error) {
	return c.AddCheckpointWithSource(projectPath, assetPaths, extensions, message, previewPath, groupId, useAsThumbnail, sendToIntegration, "")
}

// AddCheckpointWithSource freezes one source reference for all checkpoints in the batch.
func (c *CheckpointService) AddCheckpointWithSource(projectPath string, assetPaths, extensions []string, message, previewPath, groupId string, useAsThumbnail, sendToIntegration bool, sourceCheckpointId string) ([]models.Checkpoint, error) {
	return c.addCheckpointWithSourceFile(
		projectPath,
		assetPaths,
		extensions,
		"",
		message,
		previewPath,
		groupId,
		useAsThumbnail,
		sendToIntegration,
		sourceCheckpointId,
	)
}

// AddCheckpointFromFileWithSource checkpoints one asset from a Bridge-owned stable snapshot.
func (c *CheckpointService) AddCheckpointFromFileWithSource(
	projectPath string,
	assetPath string,
	extension string,
	contentPath string,
	message string,
	previewPath string,
	groupId string,
	useAsThumbnail bool,
	sendToIntegration bool,
	sourceCheckpointId string,
) ([]models.Checkpoint, error) {
	return c.addCheckpointWithSourceFile(
		projectPath,
		[]string{assetPath},
		[]string{extension},
		contentPath,
		message,
		previewPath,
		groupId,
		useAsThumbnail,
		sendToIntegration,
		sourceCheckpointId,
	)
}

func (c *CheckpointService) addCheckpointWithSourceFile(
	projectPath string,
	assetPaths []string,
	extensions []string,
	contentPath string,
	message string,
	previewPath string,
	groupId string,
	useAsThumbnail bool,
	sendToIntegration bool,
	sourceCheckpointId string,
) ([]models.Checkpoint, error) {
	releaseTransfer, admissionErr := transfer.Exclusive(projectPath)
	if admissionErr != nil {
		return nil, admissionErr
	}
	defer releaseTransfer()

	app := application.Get()
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return []models.Checkpoint{}, err
	}
	defer dbConn.Close()
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return []models.Checkpoint{}, err
	}
	if len(assetPaths) != len(extensions) {
		return nil, errors.New("asset paths and extensions must have the same length")
	}
	if contentPath != "" && len(assetPaths) != 1 {
		return nil, errors.New("a custom content path requires exactly one asset")
	}
	authorId := user.Id

	totalAssets := len(assetPaths)
	previewId := ""
	if previewPath != "" && isImageFile(previewPath) {
		tx, err := dbConn.Beginx()
		if err != nil {
			return []models.Checkpoint{}, err
		}

		preview, err := repository.CreatePreview(tx, previewPath)
		if err != nil {
			tx.Rollback()
			return []models.Checkpoint{}, err
		}
		previewId = preview.Hash
		err = tx.Commit()
		if err != nil {
			return []models.Checkpoint{}, err
		}
	}
	checkpoints := []models.Checkpoint{}
	for i, assetPath := range assetPaths {
		tx, err := dbConn.Beginx()
		if err != nil {
			return []models.Checkpoint{}, err
		}

		asset, err := repository.GetAssetByPath(tx, assetPath, extensions[i])
		if err != nil {
			return []models.Checkpoint{}, err
		}
		if err = authorizeAssetActionTx(tx, assetActionCreateCheckpoint, []string{asset.Id}); err != nil {
			tx.Rollback()
			return nil, err
		}
		callBack := func(current int, total int, message string, extraMessage string) {
			progress := output.ProgressReport{
				Title:      "Creating Checkpoint",
				Message:    asset.Name,
				Percentage: float64(current) / float64(total) * 99,
				Current:    i + 1,
				Total:      totalAssets,
			}
			app.Event.Emit("progress-update", progress)
		}

		checkpointContentPath := asset.GetFilePath()
		if contentPath != "" {
			checkpointContentPath = contentPath
		}
		checkpoint, err := repository.CreateCheckpoint(
			tx,
			asset.Id,
			message,
			"",
			"",
			0,
			0,
			checkpointContentPath,
			authorId,
			previewId,
			groupId,
			callBack,
		)
		if err != nil {
			tx.Rollback()
			return []models.Checkpoint{}, err
		}
		if sourceCheckpointId != "" {
			if err = authorizeCheckpointSourceTx(tx, sourceCheckpointId); err != nil {
				tx.Rollback()
				return nil, err
			}
			if err = repository.UpdateCheckpoint(tx, checkpoint.Id, checkpoint.Comment, &sourceCheckpointId); err != nil {
				tx.Rollback()
				return nil, err
			}
			checkpoint, err = repository.GetCheckpoint(tx, checkpoint.Id)
			if err != nil {
				tx.Rollback()
				return nil, err
			}
		}
		if previewId != "" && useAsThumbnail {
			err = repository.SetCollectionPreview(tx, asset.Id, "asset", previewId)
			if err != nil {
				tx.Rollback()
				return []models.Checkpoint{}, err
			}
		}
		checkpoints = append(checkpoints, checkpoint)
		err = tx.Commit()
		if err != nil {
			return []models.Checkpoint{}, err
		}
	}
	// Push to external integration in background (preview upload + status sync)
	// Only for single-asset checkpoints to avoid flooding the external system
	willPushToIntegration := sendToIntegration && len(checkpoints) == 1 && previewPath != ""

	if !willPushToIntegration {
		progress := output.ProgressReport{
			Title:      "Creating Checkpoint",
			Message:    "finishing up",
			Percentage: 100,
			Current:    totalAssets,
			Total:      totalAssets,
			EntityData: checkpoints,
		}
		app.Event.Emit("progress-update", progress)
	}

	if sendToIntegration && len(checkpoints) == 1 {
		go func() {
			integrationSvc := &IntegrationService{}
			if err := integrationSvc.PushToIntegration(projectPath, []string{checkpoints[0].AssetId}, checkpoints[0].Id, previewPath, checkpoints[0].Comment); err != nil {
				log.Printf("integration push failed (checkpoint still created): %v", err)
				if IsPushFailureReported(err) {
					return // PushToIntegration already emitted integration-push-failed
				}
				app.Event.Emit("integration-push-failed", map[string]interface{}{
					"error": err.Error(),
				})
			}
		}()
	}

	return checkpoints, nil
}

// AddUntrackedAsset tracks previously untracked files and creates checkpoints for them.
// Returns the newly tracked assets or an error if the operation fails.
func (c *CheckpointService) AddUntrackedAsset(projectPath, projectWorkingDir string, assetPaths []string, completed, totalAssets int, message, previewPath, groupId string) ([]models.Asset, error) {
	return c.AddUntrackedAssetWithSource(projectPath, projectWorkingDir, assetPaths, completed, totalAssets, message, previewPath, groupId, "")
}

// AddUntrackedAssetWithSource records the source of newly tracked output files.
func (c *CheckpointService) AddUntrackedAssetWithSource(projectPath, projectWorkingDir string, assetPaths []string, completed, totalAssets int, message, previewPath, groupId, sourceCheckpointId string) ([]models.Asset, error) {
	releaseTransfer, admissionErr := transfer.Exclusive(projectPath)
	if admissionErr != nil {
		return nil, admissionErr
	}
	defer releaseTransfer()

	app := application.Get()
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return []models.Asset{}, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return []models.Asset{}, err
	}
	defer tx.Rollback()

	user, err := auth_service.GetActiveUser()
	if err != nil {
		return []models.Asset{}, err
	}
	userData, err := repository.GetUser(tx, user.Id)
	if err != nil {
		return []models.Asset{}, err
	}
	userRole, err := repository.GetRole(tx, userData.RoleId)
	if err != nil {
		return []models.Asset{}, err
	}
	if !userRole.CreateAsset {
		return []models.Asset{}, error_service.ErrNotUnauthorized
	}

	collections := []models.Collection{}
	err = tx.Select(&collections, "SELECT id, collection_path FROM full_collection")
	if err != nil {
		return []models.Asset{}, err
	}
	collectionType, err := repository.GetCollectionTypeByName(tx, "generic")
	if err != nil {
		return []models.Asset{}, err
	}
	assetType, err := repository.GetAssetTypeByName(tx, "generic")
	if err != nil {
		return []models.Asset{}, err
	}
	status, err := repository.GetStatusByShortName(tx, "todo")
	if err != nil {
		return []models.Asset{}, err
	}
	statusId := status.Id
	tx.Rollback()

	collectionPathsIndex := map[string]string{}
	for _, collection := range collections {
		collectionPathsIndex[collection.CollectionPath] = collection.Id
	}

	previewId := ""
	if previewPath != "" {
		tx, err := dbConn.Beginx()
		if err != nil {
			return []models.Asset{}, err
		}

		preview, err := repository.CreatePreview(tx, previewPath)
		if err != nil {
			tx.Rollback()
			return []models.Asset{}, err
		}
		previewId = preview.Hash
		err = tx.Commit()
		if err != nil {
			return []models.Asset{}, err
		}
	}
	assets := []models.Asset{}
	state := completed
	for i, assetPath := range assetPaths {
		tx, err := dbConn.Beginx()
		if err != nil {
			return []models.Asset{}, err
		}
		defer tx.Rollback()

		assetFilePath := filepath.Join(projectWorkingDir, assetPath)
		collectionPath := utils.GetParent(assetPath)
		assetCollectionId := ""

		for _, curentCollectionPath := range utils.GetCollectionPaths(collectionPath) {
			collectionId, exists := collectionPathsIndex[curentCollectionPath]
			if !exists {
				collectionName := filepath.Base(curentCollectionPath)
				parentCollectionId := collectionPathsIndex[utils.GetParent(curentCollectionPath)]
				collectionId = uuid.New().String()
				err = repository.CreateCollectionFast(tx, collectionId, collectionName, "", collectionType.Id, parentCollectionId, "", false)
				if err != nil {
					return []models.Asset{}, err
				}
				collectionPathsIndex[curentCollectionPath] = collectionId
			}
			assetCollectionId = collectionId
		}

		assetName := strings.TrimSuffix(filepath.Base(assetPath), filepath.Ext(assetPath))

		callBack := func(current int, total int, message string, extraMessage string) {
			progress := output.ProgressReport{
				Title:      "Creating Checkpoint",
				Message:    assetName,
				Percentage: float64(current) / float64(total) * 99,
				Current:    completed + (i + 1),
				Total:      totalAssets,
			}
			app.Event.Emit("progress-update", progress)
		}
		assetId := uuid.NewString()
		err = repository.CreateAssetFast(tx, assetId, assetName, assetType.Id, assetCollectionId, true, "", assetFilePath, previewId, user.Id, message, groupId, assetPath, statusId, callBack)
		if err != nil {
			tx.Rollback()
			return []models.Asset{}, err
		}

		if sourceCheckpointId != "" {
			if err = authorizeCheckpointSourceTx(tx, sourceCheckpointId); err != nil {
				return nil, err
			}
			checkpoint, err := repository.GetLatestCheckpoint(tx, assetId)
			if err != nil {
				return nil, err
			}
			if err = repository.UpdateCheckpoint(tx, checkpoint.Id, checkpoint.Comment, &sourceCheckpointId); err != nil {
				return nil, err
			}
		}
		err = tx.Commit()
		if err != nil {
			return []models.Asset{}, err
		}
		state = completed + (i + 1)
	}
	if state == totalAssets {
		progress := output.ProgressReport{
			Title:      "Creating Checkpoint",
			Message:    "finishing up",
			Percentage: 100,
			Current:    totalAssets,
			Total:      totalAssets,
		}
		app.Event.Emit("progress-update", progress)
	}
	return assets, nil
}

// GetCheckpointTags returns the moving tags defined for an asset.
func (c *CheckpointService) GetCheckpointTags(projectPath, assetId string) ([]models.AssetCheckpointTag, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return nil, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return repository.GetCheckpointTagsForAsset(tx, assetId)
}

// GetCheckpointDependencyReferenceCounts returns exact-pin follower counts for an asset.
func (c *CheckpointService) GetCheckpointDependencyReferenceCounts(projectPath, assetId string) (map[string]int, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return nil, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return repository.GetCheckpointDependencyReferenceCounts(tx, assetId)
}

// SetCheckpointTag creates, renames, or moves an asset-scoped tag.
func (c *CheckpointService) SetCheckpointTag(projectPath, tagId, name, checkpointId string) (models.AssetCheckpointTag, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return models.AssetCheckpointTag{}, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return models.AssetCheckpointTag{}, err
	}
	defer tx.Rollback()

	checkpoint, err := repository.GetCheckpoint(tx, checkpointId)
	if err != nil {
		return models.AssetCheckpointTag{}, err
	}
	if err = authorizeAssetActionTx(tx, assetActionManageDependencies, []string{checkpoint.AssetId}); err != nil {
		return models.AssetCheckpointTag{}, err
	}
	tag, err := repository.SetCheckpointTag(tx, tagId, name, checkpointId)
	if err != nil {
		return models.AssetCheckpointTag{}, err
	}
	if err = tx.Commit(); err != nil {
		return models.AssetCheckpointTag{}, err
	}
	return tag, nil
}

// SetCheckpointTagsForGroup applies one tag name to each checkpoint in a group.
func (c *CheckpointService) SetCheckpointTagsForGroup(projectPath, name, groupId string) ([]models.AssetCheckpointTag, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return nil, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	assetIds := []string{}
	if err = tx.Select(&assetIds, `
		SELECT DISTINCT asset_id FROM asset_checkpoint
		WHERE group_id = ? AND trashed = 0
	`, groupId); err != nil {
		return nil, err
	}
	if err = authorizeAssetActionTx(tx, assetActionManageDependencies, assetIds); err != nil {
		return nil, err
	}
	tags, err := repository.SetCheckpointTagsForGroup(tx, "", name, groupId)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return tags, nil
}

// DeleteCheckpointTag removes an unreferenced checkpoint tag.
func (c *CheckpointService) DeleteCheckpointTag(projectPath, tagId string) error {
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

	tag, err := repository.GetAssetCheckpointTag(tx, tagId)
	if err != nil {
		return err
	}
	if err = authorizeAssetActionTx(tx, assetActionManageDependencies, []string{tag.AssetId}); err != nil {
		return err
	}
	if err = repository.DeleteCheckpointTag(tx, tagId); err != nil {
		return err
	}
	return tx.Commit()
}

// ViewCheckpoint creates a temporary file from a checkpoint and opens it.
// The temp file is placed in the same directory as the original asset so relative dependencies resolve correctly.
func (c *CheckpointService) ViewCheckpoint(projectPath, checkpointId, assetId, collectionName, extension string) error {
	app := application.Get()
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

	asset, err := repository.GetAsset(tx, assetId)
	if err != nil {
		return err
	}
	assetDir := filepath.Dir(asset.GetFilePath())
	assetName := strings.TrimSuffix(filepath.Base(asset.GetFilePath()), extension)
	tempFile := filepath.Join(assetDir, fmt.Sprintf("%s-checkpoint-%s%s", assetName, checkpointId[:4], extension))
	callBack := func(current int, total int, message string, extraMessage string) {
		progress := output.ProgressReport{
			Title:      "Preparing Checkpoint",
			Message:    collectionName,
			Percentage: float64(current) / float64(total) * 100,
			Current:    1,
			Total:      1,
		}
		app.Event.Emit("progress-update", progress)
	}
	err = repository.RevertToCheckpoint(tx, checkpointId, tempFile, callBack)
	if err != nil {
		return err
	}

	err = utils.LaunchFile(tempFile)
	if err != nil {
		return err
	}
	return nil
}

// GetCheckpoints retrieves all checkpoints for a specific asset.
// Returns the list of checkpoints or an error if the operation fails.
func (c *CheckpointService) GetCheckpoints(projectPath, assetId string) ([]models.Checkpoint, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return []models.Checkpoint{}, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return []models.Checkpoint{}, err
	}
	defer tx.Rollback()

	checkPoints, err := repository.GetCheckpoints(tx, assetId, false)
	if err != nil {
		return []models.Checkpoint{}, err
	}
	return checkPoints, nil
}

// GetLatestCheckpoint retrieves the most recent checkpoint for a asset.
// Returns the latest checkpoint or an error if not found.
func (c *CheckpointService) GetLatestCheckpoint(projectPath, assetId string) (models.Checkpoint, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return models.Checkpoint{}, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return models.Checkpoint{}, err
	}
	defer tx.Rollback()

	checkpoint, err := repository.GetLatestCheckpoint(tx, assetId)
	if err != nil {
		return models.Checkpoint{}, err
	}
	return checkpoint, nil
}

// ReadCodeCheckpoint materializes checkpoint text without changing the working file.
func (c *CheckpointService) ReadCodeCheckpoint(projectPath, assetId, checkpointId string) (CodeCheckpointDocument, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return CodeCheckpointDocument{}, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return CodeCheckpointDocument{}, err
	}
	defer tx.Rollback()

	asset, err := repository.GetAsset(tx, assetId)
	if err != nil {
		return CodeCheckpointDocument{}, err
	}
	checkpoint, err := repository.GetCheckpoint(tx, checkpointId)
	if err != nil {
		return CodeCheckpointDocument{}, err
	}
	if checkpoint.AssetId != asset.Id {
		return CodeCheckpointDocument{}, errors.New("checkpoint does not belong to the requested asset")
	}
	user, role, err := activeAssetRole(tx)
	if err != nil {
		return CodeCheckpointDocument{}, err
	}
	if err = authorizeCheckpointRestoreTx(tx, user, role, []string{asset.Id}); err != nil {
		return CodeCheckpointDocument{}, err
	}
	if !checkpoint.IsDownloaded {
		return CodeCheckpointDocument{}, errors.New("checkpoint content is not available locally")
	}

	temporary, err := os.CreateTemp("", ".clustta-code-checkpoint-*"+asset.Extension)
	if err != nil {
		return CodeCheckpointDocument{}, err
	}
	temporaryPath := temporary.Name()
	if err = temporary.Close(); err != nil {
		os.Remove(temporaryPath)
		return CodeCheckpointDocument{}, err
	}
	defer os.Remove(temporaryPath)

	callback := func(current int, total int, message string, extraMessage string) {}
	if err = repository.RevertToCheckpoint(tx, checkpoint.Id, temporaryPath, callback); err != nil {
		return CodeCheckpointDocument{}, err
	}
	classification, err := classifyCodeFile(temporaryPath)
	if err != nil {
		return CodeCheckpointDocument{}, err
	}
	if !classification.Text || !classification.Diffable {
		return CodeCheckpointDocument{}, fmt.Errorf("checkpoint is not diffable text: %s", classification.Reason)
	}
	data, err := os.ReadFile(temporaryPath)
	if err != nil {
		return CodeCheckpointDocument{}, err
	}
	content, _, valid := decodeCodeFile(data)
	if !valid {
		return CodeCheckpointDocument{}, errors.New("checkpoint uses an unsupported text encoding")
	}
	return CodeCheckpointDocument{
		CheckpointID:    checkpoint.Id,
		Comment:         checkpoint.Comment,
		CreatedAt:       checkpoint.CreatedAt,
		Content:         content,
		ContentIdentity: codeContentIdentity(data),
		Classification:  classification,
	}, nil
}

// AddCodeCheckpoint checkpoints staged text without replacing the working file.
func (c *CheckpointService) AddCodeCheckpoint(
	projectPath string,
	assetId string,
	content string,
	encoding string,
	expectedWorkingIdentity string,
	message string,
	previewPath string,
	groupId string,
	useAsThumbnail bool,
	sendToIntegration bool,
	sourceCheckpointId string,
) ([]models.Checkpoint, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return nil, err
	}
	tx, err := dbConn.Beginx()
	if err != nil {
		dbConn.Close()
		return nil, err
	}
	asset, err := repository.GetAsset(tx, assetId)
	if err != nil {
		tx.Rollback()
		dbConn.Close()
		return nil, err
	}
	if err = authorizeAssetActionTx(tx, assetActionCreateCheckpoint, []string{asset.Id}); err != nil {
		tx.Rollback()
		dbConn.Close()
		return nil, err
	}
	if err = tx.Rollback(); err != nil {
		dbConn.Close()
		return nil, err
	}
	if err = dbConn.Close(); err != nil {
		return nil, err
	}

	projectRoot, err := codeProjectRoot(projectPath)
	if err != nil {
		return nil, err
	}
	workingPath, err := canonicalCodeFilePath(projectRoot, asset.GetFilePath())
	if err != nil {
		return nil, err
	}
	workingData, err := os.ReadFile(workingPath)
	if err != nil {
		return nil, err
	}
	if codeContentIdentity(workingData) != expectedWorkingIdentity {
		return nil, errors.New("file changed since the staged comparison was created")
	}

	encodedContent := encodeCodeFile(content, encoding)
	if len(encodedContent) > codeFileMaximumBytes {
		return nil, errors.New("staged checkpoint exceeds the code file size limit")
	}
	temporary, err := os.CreateTemp("", ".clustta-code-stage-*"+asset.Extension)
	if err != nil {
		return nil, err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if _, err = temporary.Write(encodedContent); err != nil {
		temporary.Close()
		return nil, err
	}
	if err = temporary.Sync(); err != nil {
		temporary.Close()
		return nil, err
	}
	if err = temporary.Close(); err != nil {
		return nil, err
	}

	return c.AddCheckpointFromFileWithSource(
		projectPath,
		asset.AssetPath,
		asset.Extension,
		temporaryPath,
		message,
		previewPath,
		groupId,
		useAsThumbnail,
		sendToIntegration,
		sourceCheckpointId,
	)
}

// GetTimeline retrieves the project timeline showing checkpoint history.
// Returns the timeline data or an error if the operation fails.
func (c *CheckpointService) GetTimeline(projectPath string) ([]repository.CompatTimeline, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return []repository.CompatTimeline{}, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return []repository.CompatTimeline{}, err
	}
	defer tx.Rollback()

	timeline, err := repository.GetTimeline(tx)
	if err != nil {
		return []repository.CompatTimeline{}, err
	}
	return timeline, nil
}

// Revert reverts multiple assets to their latest checkpoints.
// Downloads missing chunks if needed and supports cancellation.
func (c *CheckpointService) Revert(projectPath, remoteUrl string, assetIds []string) (FetchResult, error) {
	return c.revert(context.Background(), projectPath, remoteUrl, assetIds, true)
}

// RevertUnmodified restores latest checkpoints without overwriting modified files.
func (c *CheckpointService) RevertUnmodified(projectPath, remoteUrl string, assetIds []string) (FetchResult, error) {
	return c.revert(context.Background(), projectPath, remoteUrl, assetIds, false)
}

// RevertContext reverts multiple assets to their latest checkpoints using the provided context.
func RevertContext(ctx context.Context, projectPath, remoteUrl string, assetIds []string) (FetchResult, error) {
	return (&CheckpointService{}).revert(ctx, projectPath, remoteUrl, assetIds, true)
}

// RevertUnmodifiedContext restores latest checkpoints without overwriting modified files using the provided context.
func RevertUnmodifiedContext(ctx context.Context, projectPath, remoteUrl string, assetIds []string) (FetchResult, error) {
	return (&CheckpointService{}).revert(ctx, projectPath, remoteUrl, assetIds, false)
}

// RevertToCheckpointActivity reverts a single asset to a specific checkpoint via the Activity Panel.
func RevertToCheckpointActivity(
	ctx context.Context,
	projectPath, remoteUrl, assetId, checkpointId string,
	onProgress func(message string, percentage int),
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	action, err := beginTransfer(ctx, projectPath, "revert", "Reverting asset")
	if err != nil {
		return err
	}
	if err = action.prepareAndWait([]string{assetId}, "", checkpointId); err != nil {
		action.finish(err)
		return err
	}
	err = revertToCheckpointAction(action, remoteUrl, assetId, checkpointId, onProgress)
	action.finish(err)
	return err
}

func revertToCheckpointAction(
	action *transferAction,
	remoteUrl, assetId, checkpointId string,
	onProgress func(message string, percentage int),
) error {
	if err := action.ctx.Err(); err != nil {
		return err
	}
	dbConn, err := utils.OpenDb(action.path)
	if err != nil {
		return err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	asset, err := repository.GetAsset(tx, assetId)
	if err != nil {
		return err
	}
	checkpoint, err := repository.GetCheckpoint(tx, checkpointId)
	if err != nil {
		return err
	}
	if checkpoint.Trashed || checkpoint.AssetId != assetId {
		return fmt.Errorf("checkpoint %s is not active for asset %s", checkpointId, assetId)
	}
	fileState, err := captureTransferFile(asset.GetFilePath())
	if err != nil {
		return err
	}
	hasMissingChunks, err := checkpoint.HasMissingChunks(tx)
	if err != nil {
		return err
	}
	if err := action.authorize(tx, []string{assetId}, hasMissingChunks); err != nil {
		return err
	}
	action.setAssetFileSizes(map[string]int64{assetId: int64(checkpoint.FileSize)})
	if !hasMissingChunks {
		action.assetProgress(assetId, downloadProgressMax)
	}
	if err = tx.Rollback(); err != nil {
		return err
	}

	if hasMissingChunks {
		downloadCallback := func(current, total int, message, extraMessage string) {
			action.downloaded(current, total, message, extraMessage)
			if onProgress != nil {
				pct := 10
				if total > 0 {
					pct = max(10, min(80, int(float64(current)/float64(total)*80)))
				}
				onProgress(message, pct)
			}
		}
		if err = sync_service.DownloadCheckpoint(action.ctx, action.path, remoteUrl, checkpointId, action.user.Id, downloadCallback); err != nil {
			if errors.Is(err, syscall.ECONNREFUSED) {
				return errors.New("download failed, connection refused")
			}
			return fmt.Errorf("download failed: %w", err)
		}
	}

	if err := action.ctx.Err(); err != nil {
		return err
	}
	releaseWrite, err := transfer.Write(action.ctx, action.path)
	if err != nil {
		return err
	}
	defer releaseWrite()

	tx, err = dbConn.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := action.authorize(tx, []string{assetId}, false); err != nil {
		return err
	}
	if err := fileState.verify(asset.GetFilePath()); err != nil {
		return err
	}
	rebuildCallback := func(current, total int, message, extraMessage string) {
		action.rebuildingAsset(assetId, 0, 1, current, total, asset.Name)
		if onProgress != nil {
			fraction := 0.0
			if total > 0 {
				fraction = min(max(float64(current)/float64(total), 0), 1)
			}
			onProgress("Restoring "+asset.Name, 80+int(fraction*19))
		}
	}
	if err = repository.RevertToCheckpoint(tx, checkpointId, asset.GetFilePath(), rebuildCallback); err != nil {
		return err
	}
	if err = tx.Rollback(); err != nil {
		return err
	}
	action.restored([]string{assetId})
	return nil
}

func (c *CheckpointService) revert(ctx context.Context, projectPath, remoteUrl string, assetIds []string, allowModified bool) (FetchResult, error) {
	if err := ctx.Err(); err != nil {
		return FetchResult{}, err
	}
	action, err := beginTransfer(ctx, projectPath, "fetch", "Downloading assets")
	if err != nil {
		return FetchResult{}, err
	}
	if err := action.prepareAndWait(assetIds, "", ""); err != nil {
		action.finish(err)
		return FetchResult{}, err
	}
	result, err := c.revertAssets(action, remoteUrl, assetIds, allowModified)
	action.finish(err)
	return result, err
}

func (c *CheckpointService) revertAssets(action *transferAction, remoteUrl string, assetIds []string, allowModified bool) (FetchResult, error) {
	uniqueIDs := make([]string, 0, len(assetIds))
	seenIDs := map[string]bool{}
	for _, id := range assetIds {
		if !seenIDs[id] {
			uniqueIDs = append(uniqueIDs, id)
			seenIDs[id] = true
		}
	}
	assetIds = uniqueIDs

	result := FetchResult{RestoredAssetIds: []string{}}
	ctx, projectPath, user := action.ctx, action.path, action.user
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return result, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return result, err
	}
	defer tx.Rollback()

	action.report(output.ProgressReport{Message: "Preparing to fetch files", Total: 1})

	if len(assetIds) == 0 {
		return result, nil
	}

	requestedAssets := []models.Asset{}
	fileStates := map[string]transferFileState{}
	for _, assetID := range assetIds {
		asset, err := repository.GetAsset(tx, assetID)
		if err != nil {
			return result, err
		}
		if err := validateRestoreFileStatus(asset.FileStatus, allowModified); err != nil {
			return result, err
		}
		state, err := captureTransferFile(asset.GetFilePath())
		if err != nil {
			return result, err
		}
		fileStates[asset.Id] = state
		requestedAssets = append(requestedAssets, asset)
	}
	if err := action.authorize(tx, assetIds, false); err != nil {
		return result, err
	}
	action.assets(requestedAssets)

	checkpointQuery, checkpointArgs, err := sqlx.In(
		"SELECT * FROM asset_checkpoint WHERE trashed = 0 AND asset_id IN (?) ORDER BY created_at DESC",
		assetIds,
	)
	if err != nil {
		return result, err
	}
	checkpointQuery = tx.Rebind(checkpointQuery)
	checkpoints := []models.Checkpoint{}
	err = tx.Select(&checkpoints, checkpointQuery, checkpointArgs...)
	if err != nil {
		return result, err
	}
	assetCheckpoints := map[string][]models.Checkpoint{}
	for _, assetCheckpoint := range checkpoints {
		assetCheckpoints[assetCheckpoint.AssetId] = append(assetCheckpoints[assetCheckpoint.AssetId], assetCheckpoint)
	}

	revertableAssetIds := make([]string, 0, len(assetIds))
	checkpointIdsToDownload := []string{}
	fileSizes := make(map[string]int64, len(assetIds))
	cachedAssetIds := make([]string, 0)
	for _, assetId := range assetIds {
		assetCheckpointList, ok := assetCheckpoints[assetId]
		if !ok || len(assetCheckpointList) == 0 {
			// Skip assets with no checkpoints (e.g. brand-new placeholder dependencies).
			continue
		}
		revertableAssetIds = append(revertableAssetIds, assetId)
		latestCheckpoint := assetCheckpointList[0]
		fileSizes[assetId] = int64(latestCheckpoint.FileSize)
		isMisssingChunks, err := latestCheckpoint.HasMissingChunks(tx)
		if err != nil {
			return result, err
		}
		if isMisssingChunks {
			checkpointIdsToDownload = append(checkpointIdsToDownload, latestCheckpoint.Id)
		} else {
			cachedAssetIds = append(cachedAssetIds, assetId)
		}
	}

	if err := action.authorize(tx, assetIds, len(checkpointIdsToDownload) > 0); err != nil {
		return result, err
	}
	action.setAssetFileSizes(fileSizes)
	for _, assetId := range cachedAssetIds {
		action.assetProgress(assetId, downloadProgressMax)
	}
	err = tx.Rollback()
	if err != nil {
		return result, err
	}

	if len(revertableAssetIds) == 0 {
		return result, nil
	}

	totalAssets := len(revertableAssetIds)
	pipeline := newRebuildPipeline(
		ctx,
		totalAssets,
		action.rebuilding,
		action.setRebuildingAsset,
		func(rebuildCtx context.Context, assetId string, index, total int, report rebuildProgressFunc) error {
			releaseWrite, err := transfer.Write(rebuildCtx, projectPath)
			if err != nil {
				return err
			}
			defer releaseWrite()
			tx, err := dbConn.Beginx()
			if err != nil {
				return err
			}
			if err := action.authorize(tx, []string{assetId}, false); err != nil {
				tx.Rollback()
				return err
			}
			asset, err := repository.GetAsset(tx, assetId)
			if err != nil {
				tx.Rollback()
				return err
			}
			callBack := func(current int, totalChunks int, message string, extraMessage string) {
				report(current, totalChunks, asset.Name)
			}
			if err := fileStates[assetId].verify(asset.GetFilePath()); err != nil {
				tx.Rollback()
				return err
			}
			if err := repository.RevertToLatestCheckpoint(tx, assetId, asset.GetFilePath(), callBack); err != nil {
				tx.Rollback()
				return err
			}
			if err := tx.Rollback(); err != nil {
				return err
			}
			result.RestoredAssetIds = append(result.RestoredAssetIds, assetId)
			action.restored(result.RestoredAssetIds)
			return nil
		},
	)
	for _, assetId := range cachedAssetIds {
		pipeline.enqueue(assetId)
	}

	if len(checkpointIdsToDownload) != 0 {
		downloadCtx := sync_service.WithAssetReadyCallback(pipeline.ctx, pipeline.enqueue)
		if err = sync_service.DownloadCheckpoints(downloadCtx, projectPath, remoteUrl, checkpointIdsToDownload, user.Id, action.downloaded); err != nil {
			pipeline.abort()
			return result, err
		}
	}

	if err := pipeline.finish(revertableAssetIds); err != nil {
		return result, err
	}
	return result, nil
}

func validateRestoreFileStatus(fileStatus string, allowModified bool) error {
	if fileStatus == "modified" && !allowModified {
		return errors.New("asset has local modifications; confirm overwrite and retry with allow_modified")
	}
	return nil
}

type dependencyBuildProgress struct {
	downloaded         func(int, int, string, string)
	rebuilding         func(int, int, int, int, string)
	rebuildingAsset    func(string, int, int, int, int, string)
	setRebuildingAsset func(string, int, int)
	assetProgress      func(string, uint8)
	setFileSizes       func(map[string]int64)
	restored           func([]string)
}

// ExecuteDependencyBuildPlan queues and restores a revalidated exact-checkpoint plan.
func (c *CheckpointService) ExecuteDependencyBuildPlan(
	projectPath, remoteUrl, rootAssetId, expectedFingerprint string,
	selectedAssetIds []string,
	allowModified bool,
) (models.DependencyBuildResult, error) {
	return ExecuteDependencyBuildPlanContext(
		context.Background(),
		projectPath,
		remoteUrl,
		rootAssetId,
		expectedFingerprint,
		selectedAssetIds,
		allowModified,
		nil,
	)
}

// ExecuteDependencyBuildPlanContext queues and restores a revalidated exact-checkpoint plan
// using the caller's cancellable context and Activity Panel coordination.
func ExecuteDependencyBuildPlanContext(
	ctx context.Context,
	projectPath, remoteUrl, rootAssetId, expectedFingerprint string,
	selectedAssetIds []string,
	allowModified bool,
	onProgress func(message string, percentage int),
) (models.DependencyBuildResult, error) {
	if expectedFingerprint == "" {
		return models.DependencyBuildResult{}, errors.New("build plan fingerprint is required")
	}
	if err := ctx.Err(); err != nil {
		return models.DependencyBuildResult{}, err
	}
	action, err := beginTransfer(ctx, projectPath, "build", "Downloading with dependencies")
	if err != nil {
		return models.DependencyBuildResult{}, err
	}
	if err = prepareDependencyBuildActivity(action, rootAssetId, expectedFingerprint, selectedAssetIds, allowModified); err != nil {
		action.finish(err)
		return models.DependencyBuildResult{}, err
	}
	result, err := (&CheckpointService{}).executeDependencyBuildPlan(
		action.ctx,
		action.path,
		remoteUrl,
		rootAssetId,
		expectedFingerprint,
		selectedAssetIds,
		allowModified,
		action.user.Id,
		true,
		dependencyBuildProgress{
			downloaded: func(current, total int, message, extra string) {
				action.downloaded(current, total, message, extra)
				if onProgress != nil {
					pct := 10
					if total > 0 {
						pct = max(10, min(80, int(float64(current)/float64(total)*80)))
					}
					onProgress(message, pct)
				}
			},
			rebuilding: func(index, count, current, total int, name string) {
				action.rebuilding(index, count, current, total, name)
				if onProgress != nil {
					fraction := 0.0
					if total > 0 {
						fraction = min(max(float64(current)/float64(total), 0), 1)
					}
					pct := 80
					if count > 0 {
						pct = 80 + int((float64(index)+fraction)/float64(count)*19)
					}
					onProgress("Restoring "+name, pct)
				}
			},
			rebuildingAsset: func(assetID string, index, count, current, total int, name string) {
				action.rebuildingAsset(assetID, index, count, current, total, name)
				if onProgress != nil {
					fraction := 0.0
					if total > 0 {
						fraction = min(max(float64(current)/float64(total), 0), 1)
					}
					pct := 80
					if count > 0 {
						pct = 80 + int((float64(index)+fraction)/float64(count)*19)
					}
					onProgress("Restoring "+name, pct)
				}
			},
			setRebuildingAsset: action.setRebuildingAsset,
			assetProgress:      action.assetProgress,
			setFileSizes:       action.setAssetFileSizes,
			restored:           action.restored,
		},
	)
	action.finish(err)
	return result, err
}

func prepareDependencyBuildActivity(
	action *transferAction,
	rootAssetId, expectedFingerprint string,
	selectedAssetIds []string,
	allowModified bool,
) error {
	db, err := utils.OpenDb(action.path)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	plan, _, err := validateDependencyBuildPlanTx(
		tx,
		rootAssetId,
		expectedFingerprint,
		selectedAssetIds,
		allowModified,
		action.user.Id,
	)
	if err != nil {
		return err
	}
	assets := make([]models.Asset, 0, len(plan.Entries))
	for _, entry := range plan.Entries {
		asset, assetErr := repository.GetAsset(tx, entry.AssetId)
		if assetErr != nil {
			return assetErr
		}
		assets = append(assets, asset)
	}
	action.assets(assets)
	if err = tx.Rollback(); err != nil {
		return err
	}
	if err = db.Close(); err != nil {
		return err
	}
	return activities.Wait(action.ctx, action.id)
}

func validateDependencyBuildPlanTx(
	tx *sqlx.Tx,
	rootAssetId, expectedFingerprint string,
	selectedAssetIds []string,
	allowModified bool,
	expectedUserId string,
) (models.DependencyBuildPlan, []string, error) {
	plan, err := repository.ResolveDependencyBuildPlan(tx, rootAssetId)
	if err != nil {
		return models.DependencyBuildPlan{}, nil, err
	}
	if plan.Fingerprint != expectedFingerprint {
		return models.DependencyBuildPlan{}, nil, errors.New("build plan is stale; resolve dependencies again")
	}
	if len(plan.Conflicts) > 0 {
		return models.DependencyBuildPlan{}, nil, errors.New("build plan contains dependency conflicts")
	}
	plan, err = selectDependencyBuildEntries(plan, selectedAssetIds)
	if err != nil {
		return models.DependencyBuildPlan{}, nil, err
	}
	user, role, err := activeAssetRole(tx)
	if err != nil {
		return models.DependencyBuildPlan{}, nil, err
	}
	if user.Id != expectedUserId {
		return models.DependencyBuildPlan{}, nil, errors.New("account changed during transfer; retry using the original account")
	}
	checkpointIdsToDownload := []string{}
	for _, entry := range plan.Entries {
		if entry.RequiresOverwrite && !allowModified {
			return models.DependencyBuildPlan{}, nil, fmt.Errorf("asset %s has local modifications; overwrite confirmation is required", entry.AssetId)
		}
		checkpoint, checkpointErr := repository.GetCheckpoint(tx, entry.CheckpointId)
		if checkpointErr != nil || checkpoint.Trashed || checkpoint.AssetId != entry.AssetId {
			return models.DependencyBuildPlan{}, nil, fmt.Errorf("checkpoint %s is no longer active for asset %s", entry.CheckpointId, entry.AssetId)
		}
		if entry.MissingChunks {
			checkpointIdsToDownload = append(checkpointIdsToDownload, entry.CheckpointId)
		}
	}
	if err = authorizeDependencyBuildTx(tx, user, role, plan); err != nil {
		return models.DependencyBuildPlan{}, nil, err
	}
	return plan, checkpointIdsToDownload, nil
}

func selectDependencyBuildEntries(
	plan models.DependencyBuildPlan,
	selectedAssetIds []string,
) (models.DependencyBuildPlan, error) {
	if selectedAssetIds == nil {
		return plan, nil
	}
	if len(selectedAssetIds) == 0 {
		return models.DependencyBuildPlan{}, errors.New("select at least one asset to download")
	}

	availableAssetIds := make(map[string]bool, len(plan.Entries))
	for _, entry := range plan.Entries {
		availableAssetIds[entry.AssetId] = true
	}
	selected := make(map[string]bool, len(selectedAssetIds))
	for _, assetId := range selectedAssetIds {
		if !availableAssetIds[assetId] {
			return models.DependencyBuildPlan{}, fmt.Errorf("asset %s is not part of the build plan", assetId)
		}
		selected[assetId] = true
	}

	entries := make([]models.DependencyBuildPlanEntry, 0, len(selected))
	for _, entry := range plan.Entries {
		if selected[entry.AssetId] {
			entries = append(entries, entry)
		}
	}
	plan.Entries = entries
	return plan, nil
}

func (c *CheckpointService) executeDependencyBuildPlan(
	ctx context.Context,
	projectPath, remoteUrl, rootAssetId, expectedFingerprint string,
	selectedAssetIds []string,
	allowModified bool,
	userId string,
	acquireWrite bool,
	progress dependencyBuildProgress,
) (models.DependencyBuildResult, error) {
	result := models.DependencyBuildResult{
		PlanFingerprint: expectedFingerprint,
		Restored:        []models.DependencyBuildPlanEntry{},
		Skipped:         []models.DependencyBuildPlanEntry{},
	}

	if expectedFingerprint == "" {
		return result, errors.New("build plan fingerprint is required")
	}
	if ctx.Err() != nil {
		return result, errors.New("operation cancelled before starting")
	}
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return result, err
	}
	defer dbConn.Close()

	tx, err := dbConn.Beginx()
	if err != nil {
		return result, err
	}
	plan, checkpointIdsToDownload, err := validateDependencyBuildPlanTx(
		tx,
		rootAssetId,
		expectedFingerprint,
		selectedAssetIds,
		allowModified,
		userId,
	)
	if err != nil {
		tx.Rollback()
		return result, err
	}
	if progress.setFileSizes != nil && len(plan.Entries) > 0 {
		fileSizes := make(map[string]int64, len(plan.Entries))
		for _, entry := range plan.Entries {
			checkpoint, checkpointErr := repository.GetCheckpoint(tx, entry.CheckpointId)
			if checkpointErr == nil {
				fileSizes[entry.AssetId] = int64(checkpoint.FileSize)
			}
		}
		progress.setFileSizes(fileSizes)
	}
	if progress.assetProgress != nil {
		for _, entry := range plan.Entries {
			if !entry.MissingChunks {
				progress.assetProgress(entry.AssetId, downloadProgressMax)
			}
		}
	}
	if err = tx.Rollback(); err != nil {
		return result, err
	}

	entryByAssetID := make(map[string]models.DependencyBuildPlanEntry, len(plan.Entries))
	allEntryAssetIDs := make([]string, 0, len(plan.Entries))
	cachedEntryAssetIDs := make([]string, 0)
	for _, entry := range plan.Entries {
		entryByAssetID[entry.AssetId] = entry
		allEntryAssetIDs = append(allEntryAssetIDs, entry.AssetId)
		if !entry.MissingChunks {
			cachedEntryAssetIDs = append(cachedEntryAssetIDs, entry.AssetId)
		}
	}

	pipeline := newRebuildPipeline(
		ctx,
		len(plan.Entries),
		progress.rebuilding,
		progress.setRebuildingAsset,
		func(rebuildCtx context.Context, assetID string, index, total int, report rebuildProgressFunc) error {
			if acquireWrite {
				releaseWrite, writeErr := transfer.Write(rebuildCtx, projectPath)
				if writeErr != nil {
					return writeErr
				}
				defer releaseWrite()
			}
			entry := entryByAssetID[assetID]
			tx, err := dbConn.Beginx()
			if err != nil {
				return err
			}
			asset, assetErr := repository.GetAsset(tx, entry.AssetId)
			if assetErr != nil {
				tx.Rollback()
				return assetErr
			}
			checkpoint, checkpointErr := repository.GetCheckpoint(tx, entry.CheckpointId)
			if checkpointErr != nil || checkpoint.Trashed || checkpoint.AssetId != entry.AssetId {
				tx.Rollback()
				return fmt.Errorf("checkpoint %s is no longer active for asset %s", entry.CheckpointId, entry.AssetId)
			}
			callback := func(current, totalChunks int, message, extraMessage string) {
				report(current, totalChunks, asset.Name)
			}
			if err = repository.RevertToCheckpoint(tx, entry.CheckpointId, asset.GetFilePath(), callback); err != nil {
				tx.Rollback()
				return err
			}
			if err = tx.Rollback(); err != nil {
				return err
			}
			result.Restored = append(result.Restored, entry)
			if progress.restored != nil {
				restoredIds := make([]string, 0, len(result.Restored))
				for _, restored := range result.Restored {
					restoredIds = append(restoredIds, restored.AssetId)
				}
				progress.restored(restoredIds)
			}
			return nil
		},
	)
	for _, assetID := range cachedEntryAssetIDs {
		pipeline.enqueue(assetID)
	}

	if len(checkpointIdsToDownload) > 0 {
		downloadCtx := sync_service.WithAssetReadyCallback(pipeline.ctx, pipeline.enqueue)
		if err = sync_service.DownloadCheckpoints(
			downloadCtx,
			projectPath,
			remoteUrl,
			checkpointIdsToDownload,
			userId,
			progress.downloaded,
		); err != nil {
			pipeline.abort()
			if errors.Is(err, syscall.ECONNREFUSED) {
				return result, errors.New("download failed, connection refused")
			}
			return result, fmt.Errorf("download failed: %w", err)
		}
	}

	if err := pipeline.finish(allEntryAssetIDs); err != nil {
		return result, err
	}
	result.PlanFingerprint = plan.Fingerprint
	return result, nil
}

// RevertAssetPaths reverts assets by their file paths to latest checkpoints.
// Downloads missing chunks if needed and supports cancellation.
func (c *CheckpointService) RevertAssetPaths(projectPath, remoteUrl string, assetPaths []string) error {
	releaseTransfer, admissionErr := transfer.Exclusive(projectPath)
	if admissionErr != nil {
		return admissionErr
	}
	defer releaseTransfer()

	defer reset()

	ctx := getContext()
	if ctx.Err() != nil {
		return errors.New("operation cancelled before starting")
	}

	app := application.Get()
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}

	errChan := make(chan error, 1)
	progressChan := make(chan output.ProgressReport, 10)

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case progress, ok := <-progressChan:
				if !ok {
					return
				}
				if app != nil {
					app.Event.Emit("progress-update", progress)
				}
			}
		}
	}()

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

	quotedAssetPaths := make([]string, len(assetPaths))
	for i, assetPath := range assetPaths {
		quotedAssetPaths[i] = fmt.Sprintf("\"%s\"", assetPath)
	}

	assetIds := []string{}
	err = tx.Select(&assetIds, fmt.Sprintf("SELECT id FROM full_asset WHERE trashed = 0 AND (asset_path || extension) IN (%s) ORDER BY created_at DESC", strings.Join(quotedAssetPaths, ",")))
	if err != nil {
		return err
	}

	select {
	case <-ctx.Done():
		return errors.New("operation cancelled")
	case progressChan <- output.ProgressReport{
		Title:      "Reverting",
		Message:    "Preparing to Revert",
		Percentage: 0,
		Current:    1,
		Total:      1,
	}:
	}

	quotedAssetIds := make([]string, len(assetIds))
	for i, id := range assetIds {
		quotedAssetIds[i] = fmt.Sprintf("\"%s\"", id)
	}
	checkpoints := []models.Checkpoint{}
	err = tx.Select(&checkpoints, fmt.Sprintf("SELECT * FROM asset_checkpoint WHERE trashed = 0 AND asset_id IN (%s) ORDER BY created_at DESC", strings.Join(quotedAssetIds, ",")))
	if err != nil {
		return err
	}
	assetCheckpoints := map[string][]models.Checkpoint{}
	for _, assetCheckpoint := range checkpoints {
		assetCheckpoints[assetCheckpoint.AssetId] = append(assetCheckpoints[assetCheckpoint.AssetId], assetCheckpoint)
	}

	checkpointIdsToDownload := []string{}
	for _, assetId := range assetIds {
		latestCheckpoint := assetCheckpoints[assetId][0]
		isMisssingChunks, err := latestCheckpoint.HasMissingChunks(tx)
		if err != nil {
			return err
		}
		if isMisssingChunks {
			checkpointIdsToDownload = append(checkpointIdsToDownload, latestCheckpoint.Id)
		}
	}

	err = tx.Rollback()
	if err != nil {
		return err
	}

	if len(checkpointIdsToDownload) != 0 {
		callBack := func(current int, total int, message string, extraMessage string) {
			if ctx.Err() != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case progressChan <- output.ProgressReport{
				Title:        "Downloading files",
				Message:      message,
				Percentage:   (float64(current) / float64(total) * 99),
				Current:      1,
				Total:        1,
				ExtraMessage: extraMessage,
			}:
			default: // Skip progress update if channel is full
			}
		}

		go func() {
			err := sync_service.DownloadCheckpoints(ctx, projectPath, remoteUrl, checkpointIdsToDownload, user.Id, callBack)
			if ctx.Err() == nil { // Only send error if not cancelled
				errChan <- err
			}
		}()

		select {
		case err = <-errChan:
			if err != nil {
				if errors.Is(err, syscall.ECONNREFUSED) {
					return errors.New("download failed, connection refused")
				}
				return errors.New("download failed, check your connection")
			}
		case <-ctx.Done():
			close(progressChan) // Stop progress updates
			return errors.New("cancelled")
		}
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	totalAssets := len(assetIds)
	for i, assetId := range assetIds {
		tx, err := dbConn.Beginx()
		if err != nil {
			return err
		}
		asset, err := repository.GetAsset(tx, assetId)
		if err != nil {
			return err
		}
		callBack := func(current int, total int, message string, extraMessage string) {
			progress := output.ProgressReport{
				Title:      "Reverting",
				Message:    asset.Name,
				Percentage: float64(current) / float64(total) * 100,
				Current:    i + 1,
				Total:      totalAssets,
			}
			app.Event.Emit("progress-update", progress)
		}

		err = repository.RevertToLatestCheckpoint(tx, assetId, asset.GetFilePath(), callBack)
		if err != nil {
			tx.Rollback()
			return err
		}
		tx.Rollback()
	}
	if err = clearChunkCache(projectPath, dbConn); err != nil {
		return err
	}

	close(progressChan)
	progress := output.ProgressReport{
		Title:      "Reverting",
		Message:    "Reverting",
		Percentage: 100,
		Current:    1,
		Total:      1,
	}
	app.Event.Emit("progress-update", progress)
	return nil
}

func (c *CheckpointService) RevertProject(projectPath, remoteUrl string, checkpointTime string) error {
	releaseTransfer, admissionErr := transfer.Exclusive(projectPath)
	if admissionErr != nil {
		return admissionErr
	}
	defer releaseTransfer()

	defer reset() // Ensure context is reset when we're done

	ctx := getContext()
	if ctx.Err() != nil {
		return errors.New("operation cancelled before starting")
	}

	app := application.Get()
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}

	// Create buffered channels to prevent blocking
	errChan := make(chan error, 1)
	progressChan := make(chan output.ProgressReport, 10)

	// Start progress update goroutine
	go func() {
		for {
			select {
			case <-ctx.Done():
				return // Exit immediately on cancellation
			case progress, ok := <-progressChan:
				if !ok {
					return
				}
				if app != nil {
					app.Event.Emit("progress-update", progress)
				}
			}
		}
	}()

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

	// Initial progress
	select {
	case <-ctx.Done():
		return errors.New("operation cancelled")
	case progressChan <- output.ProgressReport{
		Title:      "Reverting",
		Message:    "Preparing to Revert",
		Percentage: 0,
		Current:    1,
		Total:      1,
	}:
	}

	unixTime, err := time.Parse(time.RFC3339, checkpointTime)
	if err != nil {
		return err
	}
	checkpoints, err := repository.GetLatestCheckpointsByTime(tx, unixTime.Unix())
	if err != nil {
		return err
	}

	checkpointIdsToDownload := []string{}
	for _, checkpoint := range checkpoints {
		isMisssingChunks, err := checkpoint.HasMissingChunks(tx)
		if err != nil {
			return err
		}
		if isMisssingChunks {
			checkpointIdsToDownload = append(checkpointIdsToDownload, checkpoint.Id)
		}
	}

	err = tx.Rollback()
	if err != nil {
		return err
	}

	if len(checkpointIdsToDownload) != 0 {
		callBack := func(current int, total int, message string, extraMessage string) {
			if ctx.Err() != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case progressChan <- output.ProgressReport{
				Title:        "Downloading files",
				Message:      message,
				Percentage:   (float64(current) / float64(total) * 99),
				Current:      1,
				Total:        1,
				ExtraMessage: extraMessage,
			}:
			default: // Skip progress update if channel is full
			}
		}

		go func() {
			err := sync_service.DownloadCheckpoints(ctx, projectPath, remoteUrl, checkpointIdsToDownload, user.Id, callBack)
			if ctx.Err() == nil { // Only send error if not cancelled
				errChan <- err
			}
		}()

		select {
		case err = <-errChan:
			if err != nil {
				if errors.Is(err, syscall.ECONNREFUSED) {
					return errors.New("download failed, connection refused")
				}
				return errors.New("download failed, check your connection")
			}
		case <-ctx.Done():
			close(progressChan) // Stop progress updates
			return errors.New("cancelled")
		}
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	totalAssets := len(checkpoints)
	for i, checkpoint := range checkpoints {
		tx, err := dbConn.Beginx()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		asset, err := repository.GetAsset(tx, checkpoint.AssetId)
		if err != nil {
			tx.Rollback()
			return err
		}
		callBack := func(current int, total int, message string, extraMessage string) {
			progress := output.ProgressReport{
				Title:      "Reverting",
				Message:    asset.Name,
				Percentage: float64(current) / float64(total) * 100,
				Current:    i + 1,
				Total:      totalAssets,
			}
			app.Event.Emit("progress-update", progress)
		}
		assetFilePath := asset.GetFilePath()
		if utils.FileExists(assetFilePath) {
			fileXXHash, err := utils.GenerateXXHashChecksum(assetFilePath)
			if err != nil {
				return err
			}
			if fileXXHash == checkpoint.XXHashChecksum {
				progress := output.ProgressReport{
					Title:      "Reverting",
					Message:    asset.Name,
					Percentage: 100,
					Current:    i + 1,
					Total:      totalAssets,
				}
				if app != nil {
					app.Event.Emit("progress-update", progress)
				}
				tx.Rollback()
				continue // Skip if the file is already in the correct state
			}
		}
		err = repository.RevertToCheckpoint(tx, checkpoint.Id, assetFilePath, callBack)
		if err != nil {
			tx.Rollback()
			return err
		}
		tx.Rollback()
	}
	if err = clearChunkCache(projectPath, dbConn); err != nil {
		return err
	}

	close(progressChan)
	progress := output.ProgressReport{
		Title:      "Reverting",
		Message:    "Reverting",
		Percentage: 100,
		Current:    1,
		Total:      1,
	}
	app.Event.Emit("progress-update", progress)
	return nil
}

func (c *CheckpointService) AddMissingGroupIds(projectPath string) error {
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

	totalUpdated, totalGroups, err := repository.AddMissingGroupIds(tx)
	if err != nil {
		tx.Rollback()
		return err
	}

	output.Message(fmt.Sprintf("Migration completed: Updated %d checkpoints into %d groups (marked as not synced)", totalUpdated, totalGroups))

	tx.Commit()
	return nil
}

// SquashAssets combines multiple untracked files into a single asset with sequential checkpoints.
// The first file becomes the initial checkpoint, and subsequent files are added as additional checkpoints.
func (c *CheckpointService) SquashAssets(projectPath, projectWorkingDir string, filePaths []string, assetName, collectionId string, deleteSourceFiles bool, checkpointComments []string) (models.Asset, error) {
	releaseTransfer, admissionErr := transfer.Exclusive(projectPath)
	if admissionErr != nil {
		return models.Asset{}, admissionErr
	}
	defer releaseTransfer()

	if len(filePaths) < 2 {
		return models.Asset{}, errors.New("at least two files are required for squash")
	}
	if len(filePaths) > 99 {
		return models.Asset{}, errors.New("cannot squash more than 99 files")
	}
	if assetName == "" {
		return models.Asset{}, errors.New("asset name cannot be empty")
	}
	if len(checkpointComments) != len(filePaths) {
		return models.Asset{}, errors.New("checkpoint comments count must match file paths count")
	}

	app := application.Get()
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return models.Asset{}, err
	}
	defer dbConn.Close()

	user, err := auth_service.GetActiveUser()
	if err != nil {
		return models.Asset{}, err
	}

	// Look up required types and status
	tx, err := dbConn.Beginx()
	if err != nil {
		return models.Asset{}, err
	}
	userData, err := repository.GetUser(tx, user.Id)
	if err != nil {
		tx.Rollback()
		return models.Asset{}, err
	}
	userRole, err := repository.GetRole(tx, userData.RoleId)
	if err != nil {
		tx.Rollback()
		return models.Asset{}, err
	}
	if !userRole.CreateAsset {
		tx.Rollback()
		return models.Asset{}, error_service.ErrNotUnauthorized
	}
	assetType, err := repository.GetAssetTypeByName(tx, "generic")
	if err != nil {
		tx.Rollback()
		return models.Asset{}, err
	}
	status, err := repository.GetStatusByShortName(tx, "todo")
	if err != nil {
		tx.Rollback()
		return models.Asset{}, err
	}
	statusId := status.Id
	tx.Rollback()

	totalFiles := len(filePaths)
	groupId := uuid.New().String()
	assetId := uuid.New().String()
	// Determine the asset path relative to working dir using the first file
	firstFilePath := filePaths[0]
	if projectWorkingDir == "" {
		return models.Asset{}, errors.New("project working directory cannot be empty")
	}
	firstRelPath, err := filepath.Rel(projectWorkingDir, firstFilePath)
	if err != nil {
		return models.Asset{}, fmt.Errorf("failed to compute relative path: %w", err)
	}

	// Rebuild the asset path with the new asset name
	extension := filepath.Ext(firstFilePath)
	assetDir := filepath.Dir(firstRelPath)
	assetRelPath := filepath.Join(assetDir, assetName+extension)
	assetAbsPath := filepath.Join(projectWorkingDir, assetRelPath)

	// Step 1: Create the asset + first checkpoint from the first file
	app.Event.Emit("progress-update", output.ProgressReport{
		Title:      "Squashing Assets",
		Message:    filepath.Base(filePaths[0]),
		Percentage: 0,
		Current:    1,
		Total:      totalFiles,
	})

	tx, err = dbConn.Beginx()
	if err != nil {
		return models.Asset{}, err
	}
	comment := checkpointComments[0]
	callBack := func(current int, total int, message string, extraMessage string) {
		progress := output.ProgressReport{
			Title:      "Squashing Assets",
			Message:    assetName,
			Percentage: float64(current) / float64(total) * 99,
			Current:    1,
			Total:      totalFiles,
		}
		app.Event.Emit("progress-update", progress)
	}
	err = repository.CreateAssetFast(tx, assetId, assetName, assetType.Id, collectionId, true, "", firstFilePath, "", user.Id, comment, groupId, assetRelPath, statusId, callBack)
	if err != nil {
		tx.Rollback()
		return models.Asset{}, fmt.Errorf("failed to create asset from first file: %w", err)
	}
	err = tx.Commit()
	if err != nil {
		return models.Asset{}, err
	}

	// Step 2: Create checkpoints from subsequent files
	for i := 1; i < len(filePaths); i++ {
		filePath := filePaths[i]
		checkpointComment := checkpointComments[i]

		tx, err = dbConn.Beginx()
		if err != nil {
			return models.Asset{}, err
		}

		callBack := func(current int, total int, message string, extraMessage string) {
			progress := output.ProgressReport{
				Title:      "Squashing Assets",
				Message:    filepath.Base(filePath),
				Percentage: float64(current) / float64(total) * 99,
				Current:    i + 1,
				Total:      totalFiles,
			}
			app.Event.Emit("progress-update", progress)
		}

		_, err = repository.CreateCheckpoint(tx, assetId, checkpointComment, "", "", 0, 0, filePath, user.Id, "", groupId, callBack)
		if err != nil {
			tx.Rollback()
			if err.Error() == "file not modified" {
				continue
			}
			return models.Asset{}, fmt.Errorf("failed to create checkpoint %s: %w", checkpointComment, err)
		}

		err = tx.Commit()
		if err != nil {
			return models.Asset{}, err
		}
	}

	// Step 3: Rename/copy the latest file to the asset's working path
	latestFilePath := filePaths[len(filePaths)-1]
	if latestFilePath != assetAbsPath {
		assetDir := filepath.Dir(assetAbsPath)
		err = os.MkdirAll(assetDir, os.ModePerm)
		if err != nil {
			return models.Asset{}, fmt.Errorf("failed to create directory for working file: %w", err)
		}
		data, err := os.ReadFile(latestFilePath)
		if err != nil {
			return models.Asset{}, fmt.Errorf("failed to read latest file: %w", err)
		}
		err = os.WriteFile(assetAbsPath, data, 0644)
		if err != nil {
			return models.Asset{}, fmt.Errorf("failed to write working file: %w", err)
		}
	}

	// Step 5: Delete source files if requested
	if deleteSourceFiles {
		for _, filePath := range filePaths {
			if filePath == assetAbsPath {
				continue
			}
			os.Remove(filePath)
		}
	}

	// Step 6: Return the created asset
	tx, err = dbConn.Beginx()
	if err != nil {
		return models.Asset{}, err
	}
	defer tx.Rollback()
	asset, err := repository.GetAsset(tx, assetId)
	if err != nil {
		return models.Asset{}, fmt.Errorf("failed to retrieve created asset: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return models.Asset{}, err
	}

	app.Event.Emit("progress-update", output.ProgressReport{
		Title:      "Squashing Assets",
		Message:    "Complete",
		Percentage: 100,
		Current:    totalFiles,
		Total:      totalFiles,
	})

	return asset, nil
}

// ResolveCheckpointSource returns an exact source ID, resolving Latest only when requested.
func (c *CheckpointService) ResolveCheckpointSource(projectPath, assetId, checkpointId string) (string, error) {
	db, err := utils.OpenDb(projectPath)
	if err != nil {
		return "", err
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	id, err := repository.ResolveCheckpointSource(tx, assetId, checkpointId)
	if err != nil {
		return "", err
	}
	if id == nil {
		return "", nil
	}
	if err = authorizeCheckpointSourceTx(tx, *id); err != nil {
		return "", err
	}
	return *id, nil
}

// GetCheckpoint retrieves a checkpoint for source selection and editing.
func (c *CheckpointService) GetCheckpoint(projectPath, checkpointId string) (models.Checkpoint, error) {
	db, err := utils.OpenDb(projectPath)
	if err != nil {
		return models.Checkpoint{}, err
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return models.Checkpoint{}, err
	}
	defer tx.Rollback()
	if err = authorizeCheckpointSourceTx(tx, checkpointId); err != nil {
		return models.Checkpoint{}, err
	}
	return repository.GetCheckpoint(tx, checkpointId)
}

// UpdateCheckpoint saves comment, source, and optional tag changes in one transaction.
func (c *CheckpointService) UpdateCheckpoint(projectPath, checkpointId, comment, sourceCheckpointId string, tagNames []string) error {
	db, err := utils.OpenDb(projectPath)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	checkpoint, err := repository.GetCheckpoint(tx, checkpointId)
	if err != nil {
		return err
	}
	if err = authorizeAssetActionTx(tx, assetActionCreateCheckpoint, []string{checkpoint.AssetId}); err != nil {
		return err
	}
	var sourceId *string
	if sourceCheckpointId != "" {
		if checkpoint.SourceCheckpointId == nil || *checkpoint.SourceCheckpointId != sourceCheckpointId {
			if err = authorizeCheckpointSourceTx(tx, sourceCheckpointId); err != nil {
				return err
			}
		}
		sourceId = &sourceCheckpointId
	}
	if err = repository.UpdateCheckpoint(tx, checkpointId, comment, sourceId); err != nil {
		return err
	}
	if tagNames != nil {
		if err = authorizeAssetActionTx(tx, assetActionManageDependencies, []string{checkpoint.AssetId}); err != nil {
			return err
		}
		assignments, err := repository.GetCheckpointTagsForAsset(tx, checkpoint.AssetId)
		if err != nil {
			return err
		}
		wanted := make(map[string]bool)
		for _, name := range tagNames {
			wanted[strings.ToLower(strings.TrimSpace(name))] = true
		}
		for _, assignment := range assignments {
			if assignment.CheckpointId == checkpointId && !wanted[strings.ToLower(assignment.Name)] {
				if err = repository.DeleteCheckpointTag(tx, assignment.Id); err != nil {
					return err
				}
			}
		}
		for _, name := range tagNames {
			if _, err = repository.SetCheckpointTag(tx, "", name, checkpointId); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func authorizeCheckpointSourceTx(tx *sqlx.Tx, checkpointId string) error {
	checkpoint, err := repository.GetCheckpoint(tx, checkpointId)
	if err != nil {
		return err
	}
	return authorizeAssetActionTx(tx, assetActionRevertCheckpoint, []string{checkpoint.AssetId})
}
