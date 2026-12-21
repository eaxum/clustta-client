package sync_service

import (
	"bytes"
	"clustta/internal/auth_service"
	"clustta/internal/chunk_service"
	"clustta/internal/constants"
	"clustta/internal/projecthttp"
	"clustta/internal/repository"
	"clustta/internal/repository/repositorypb"
	"clustta/internal/settings"
	"clustta/internal/utils"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	kzstd "github.com/klauspost/compress/zstd"
	"google.golang.org/protobuf/proto"
)

// PublishRemoteMetadataHook is registered by package update to avoid an import cycle.
// When it returns handled=true, PushData/PushAssetData skip the legacy /data POST.
var PublishRemoteMetadataHook func(ctx context.Context, dbConn *sqlx.DB, projectPath, remoteURL, userID string, data ProjectData) (bool, error)

func PushData(ctx context.Context, projectPath, remoteUrl string, userId string, callback func(int, int, string, string)) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	metadataOnlyStorage, err := settings.GetMetadataOnlyStorage()
	if err != nil {
		return err
	}
	reclaimProgress := func() {
		if callback != nil {
			callback(1, 1, "Reclaiming archive space", "")
		}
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

	data, err := LoadChangedData(tx)
	if err != nil {
		return err
	}
	if data.IsEmpty() {
		if metadataOnlyStorage && (utils.IsValidURL(remoteUrl) || utils.FileExists(remoteUrl)) {
			if err = repository.ClearChunkCache(tx); err != nil {
				return err
			}
			if err = tx.Commit(); err != nil {
				return err
			}
			if err = repository.VacuumIfNeeded(dbConn, projectPath, reclaimProgress); err != nil {
				log.Printf("Failed to reclaim project archive space: %v", err)
			}
		}
		return nil
	}

	pdData := repositorypb.ProjectData{
		ProjectPreview:      data.ProjectPreview,
		ProjectConfigs:      repository.ToPbProjectConfigs(data.ProjectConfigs),
		CollectionTypes:     repository.ToPbCollectionTypes(data.CollectionTypes),
		Collections:         repository.ToPbCollections(data.Collections),
		CollectionAssignees: repository.ToPbCollectionAssignees(data.CollectionAssignees),

		AssetTypes:             repository.ToPbAssetTypes(data.AssetTypes),
		Assets:                 repository.ToPbAssets(data.Assets),
		AssetCheckpoints:       repository.ToPbCheckpoints(data.AssetCheckpoints),
		AssetDependencies:      repository.ToPbAssetDependencies(data.AssetDependencies),
		AssetCheckpointTags:    repository.ToPbAssetCheckpointTags(data.AssetCheckpointTags),
		CollectionDependencies: repository.ToPbCollectionDependencies(data.CollectionDependencies),

		Statuses:        repository.ToPbStatuses(data.Statuses),
		DependencyTypes: repository.ToPbDependencyTypes(data.DependencyTypes),

		Users: repository.ToPbUsers(data.Users),
		Roles: repository.ToPbRoles(data.Roles),

		Templates: repository.ToPbTemplates(data.Templates),

		Workflows:           repository.ToPbWorkflows(data.Workflows),
		WorkflowLinks:       repository.ToPbWorkflowLinks(data.WorkflowLinks),
		WorkflowCollections: repository.ToPbWorkflowCollections(data.WorkflowCollections),
		WorkflowAssets:      repository.ToPbWorkflowAssets(data.WorkflowAssets),

		Tags:      repository.ToPbTags(data.Tags),
		AssetTags: repository.ToPbAssetTags(data.AssetTags),

		Tomb: repository.ToPbTombs(data.Tombs),

		IntegrationProjects:           repository.ToPbIntegrationProjects(data.IntegrationProjects),
		IntegrationCollectionMappings: repository.ToPbIntegrationCollectionMappings(data.IntegrationCollectionMappings),
		IntegrationAssetMappings:      repository.ToPbIntegrationAssetMappings(data.IntegrationAssetMappings),
	}

	dataByte, err := proto.Marshal(&pdData)
	if err != nil {
		return err
	}

	encoder, err := kzstd.NewWriter(nil, kzstd.WithEncoderLevel(kzstd.SpeedDefault))
	if err != nil {
		return err
	}
	compressedData := encoder.EncodeAll(dataByte, nil)
	encoder.Close()

	chunks := []string{}
	chunkSet := make(map[string]bool)
	for _, AssetCheckpoint := range data.AssetCheckpoints {
		chunksString := AssetCheckpoint.Chunks
		chunkHashes := strings.Split(chunksString, ",")
		for _, chunkHash := range chunkHashes {
			if !chunkSet[chunkHash] {
				chunkSet[chunkHash] = true
				chunks = append(chunks, chunkHash)
			}
		}

	}
	for _, Template := range data.Templates {
		chunksString := Template.Chunks
		chunkHashes := strings.Split(chunksString, ",")
		for _, chunkHash := range chunkHashes {
			if !chunkSet[chunkHash] {
				chunkSet[chunkHash] = true
				chunks = append(chunks, chunkHash)
			}
		}

	}

	remoteMissingChunks, err := FetchMissingChunks(ctx, remoteUrl, userId, chunks)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(remoteMissingChunks) > 0 {
		remoteMissingChunksInfo, err := chunk_service.GetChunksInfo(tx, remoteMissingChunks)
		if err != nil {
			return err
		}
		err = chunk_service.PushChunksBatch(ctx, tx, remoteUrl, userId, remoteMissingChunksInfo, callback)
		if err != nil {
			return err
		}
	}

	previewIds := []string{}
	previewSet := make(map[string]bool)
	if data.ProjectPreview != "" && !previewSet[data.ProjectPreview] {
		previewSet[data.ProjectPreview] = true
		previewIds = append(previewIds, data.ProjectPreview)
	}
	for _, asset := range data.Assets {
		if asset.PreviewId != "" && !previewSet[asset.PreviewId] {
			previewSet[asset.PreviewId] = true
			previewIds = append(previewIds, asset.PreviewId)
		}
	}
	for _, collection := range data.Collections {
		if collection.PreviewId != "" && !previewSet[collection.PreviewId] {
			previewSet[collection.PreviewId] = true
			previewIds = append(previewIds, collection.PreviewId)
		}
	}
	for _, assetCheckpoint := range data.AssetCheckpoints {
		if assetCheckpoint.PreviewId != "" && !previewSet[assetCheckpoint.PreviewId] {
			previewSet[assetCheckpoint.PreviewId] = true
			previewIds = append(previewIds, assetCheckpoint.PreviewId)
		}
	}

	remoteMissingPreviews, err := FetchMissingPreviews(ctx, remoteUrl, userId, previewIds)
	if err != nil {
		return err
	}

	if len(remoteMissingPreviews) > 0 {
		err = repository.PushPreviews(tx, remoteUrl, userId, remoteMissingPreviews, callback)
		if err != nil {
			return err
		}
	}

	if utils.IsValidURL(remoteUrl) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if PublishRemoteMetadataHook != nil {
			// Release read tx before PublishRemoteMetadataHook opens short write transactions.
			_ = tx.Rollback()
			handled, pubErr := PublishRemoteMetadataHook(ctx, dbConn, projectPath, remoteUrl, userId, data)
			if handled {
				if pubErr != nil {
					return pubErr
				}
				if metadataOnlyStorage {
					if ctx2, cerr := dbConn.Beginx(); cerr == nil {
						if clrErr := repository.ClearChunkCache(ctx2); clrErr == nil {
							_ = ctx2.Commit()
						} else {
							_ = ctx2.Rollback()
						}
					}
					if err = repository.VacuumIfNeeded(dbConn, projectPath, reclaimProgress); err != nil {
						log.Printf("Failed to reclaim project archive space: %v", err)
					}
				}
				return nil
			}
			var beginErr error
			tx, beginErr = dbConn.Beginx()
			if beginErr != nil {
				return beginErr
			}
		}
		dataUrl := remoteUrl + "/data"

		req, err := http.NewRequestWithContext(ctx, "POST", dataUrl, bytes.NewBuffer(compressedData))
		if err != nil {
			return err
		}
		req.Header.Set("Clustta-Agent", constants.USER_AGENT)
		auth_service.AttachBearerToken(req)

		client := &http.Client{
			Timeout: 10 * time.Minute,
		}
		response, err := projecthttp.New(client).Do(req)
		if err != nil {
			return err
		}
		defer response.Body.Close()

		responseCode := response.StatusCode
		switch responseCode {
		case 200:
			err = utils.SetTablesToSynced(tx, ProjectTables)
			if err != nil {
				return err
			}
			if err = repository.MarkSyncableProjectConfigsSynced(tx); err != nil {
				return err
			}
			if metadataOnlyStorage {
				if err = repository.ClearChunkCache(tx); err != nil {
					return err
				}
			}
			err = tx.Commit()
			if err != nil {
				return err
			}
			if metadataOnlyStorage {
				if err = repository.VacuumIfNeeded(dbConn, projectPath, reclaimProgress); err != nil {
					log.Printf("Failed to reclaim project archive space: %v", err)
				}
			}
			return nil
		case 409:
			body, err := io.ReadAll(response.Body)
			if err != nil {
				return fmt.Errorf("failed to read conflict response: %w", err)
			}

			var result WriteResult
			if err := json.Unmarshal(body, &result); err != nil {
				return fmt.Errorf("failed to parse conflict response: %w", err)
			}

			return &SyncConflictError{Conflicts: result.Conflicts}
		default:
			body, err := io.ReadAll(response.Body)
			if err != nil {
				return err
			}
			return errors.New(string(body))
		}
	} else if utils.FileExists(remoteUrl) {
		db, err := utils.OpenDb(remoteUrl)
		if err != nil {
			return err
		}
		defer db.Close()
		remoteTx, err := db.Beginx()
		if err != nil {
			return err
		}
		err = WriteProjectData(remoteTx, data, true)
		if err != nil {
			return err
		}
		err = remoteTx.Commit()
		if err != nil {
			remoteTx.Rollback()
			return err
		}

		err = utils.SetTablesToSynced(tx, ProjectTables)
		if err != nil {
			return err
		}
		if err = repository.MarkSyncableProjectConfigsSynced(tx); err != nil {
			return err
		}
		if metadataOnlyStorage {
			if err = repository.ClearChunkCache(tx); err != nil {
				return err
			}
		}
		err = tx.Commit()
		if err != nil {
			return err
		}
		if metadataOnlyStorage {
			if err = repository.VacuumIfNeeded(dbConn, projectPath, reclaimProgress); err != nil {
				log.Printf("Failed to reclaim project archive space: %v", err)
			}
		}

		return nil
	} else {
		return fmt.Errorf("invalid url:%s", remoteUrl)
	}
}

// PushAssetData loads a single asset and its checkpoints, uploads their chunks and previews,
// then pushes the metadata to the server. On success it marks only the pushed rows as synced.
func PushAssetData(projectPath, remoteUrl, userId, assetId string, callback func(int, int, string, string)) error {
	if !utils.IsValidURL(remoteUrl) {
		return fmt.Errorf("invalid remote URL: %s", remoteUrl)
	}
	metadataOnlyStorage, err := settings.GetMetadataOnlyStorage()
	if err != nil {
		return err
	}
	reclaimProgress := func() {
		if callback != nil {
			callback(1, 1, "Reclaiming archive space", "")
		}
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

	data, err := LoadAssetData(tx, assetId)
	if err != nil {
		return err
	}
	if data.IsEmpty() {
		return nil
	}

	// Collect chunk hashes from checkpoints
	chunks := []string{}
	chunkSet := make(map[string]bool)
	for _, cp := range data.AssetCheckpoints {
		if cp.Chunks == "" {
			continue
		}
		for _, hash := range strings.Split(cp.Chunks, ",") {
			if !chunkSet[hash] {
				chunkSet[hash] = true
				chunks = append(chunks, hash)
			}
		}
	}

	// Upload missing chunks
	if len(chunks) > 0 {
		remoteMissing, err := FetchMissingChunks(context.Background(), remoteUrl, userId, chunks)
		if err != nil {
			return err
		}
		if len(remoteMissing) > 0 {
			chunkInfos, err := chunk_service.GetChunksInfo(tx, remoteMissing)
			if err != nil {
				return err
			}
			err = chunk_service.PushChunksBatch(context.Background(), tx, remoteUrl, userId, chunkInfos, callback)
			if err != nil {
				return err
			}
		}
	}

	// Collect and upload missing previews
	previewIds := []string{}
	previewSet := make(map[string]bool)
	for _, asset := range data.Assets {
		if asset.PreviewId != "" && !previewSet[asset.PreviewId] {
			previewSet[asset.PreviewId] = true
			previewIds = append(previewIds, asset.PreviewId)
		}
	}
	for _, cp := range data.AssetCheckpoints {
		if cp.PreviewId != "" && !previewSet[cp.PreviewId] {
			previewSet[cp.PreviewId] = true
			previewIds = append(previewIds, cp.PreviewId)
		}
	}

	if len(previewIds) > 0 {
		remoteMissingPreviews, err := FetchMissingPreviews(context.Background(), remoteUrl, userId, previewIds)
		if err != nil {
			return err
		}
		if len(remoteMissingPreviews) > 0 {
			err = repository.PushPreviews(tx, remoteUrl, userId, remoteMissingPreviews, callback)
			if err != nil {
				return err
			}
		}
	}

	// Serialize and push metadata
	pdData := repositorypb.ProjectData{
		Assets:           repository.ToPbAssets(data.Assets),
		AssetCheckpoints: repository.ToPbCheckpoints(data.AssetCheckpoints),
		Collections:      repository.ToPbCollections(data.Collections),
	}

	dataByte, err := proto.Marshal(&pdData)
	if err != nil {
		return err
	}
	encoder, err := kzstd.NewWriter(nil, kzstd.WithEncoderLevel(kzstd.SpeedDefault))
	if err != nil {
		return err
	}
	compressedData := encoder.EncodeAll(dataByte, nil)
	encoder.Close()

	if PublishRemoteMetadataHook != nil {
		_ = tx.Rollback()
		handled, pubErr := PublishRemoteMetadataHook(context.Background(), dbConn, projectPath, remoteUrl, userId, data)
		if handled {
			if pubErr != nil {
				return pubErr
			}
			if metadataOnlyStorage {
				if ctx2, cerr := dbConn.Beginx(); cerr == nil {
					if clrErr := repository.ClearSyncedChunkCache(ctx2); clrErr == nil {
						_ = ctx2.Commit()
					} else {
						_ = ctx2.Rollback()
					}
				}
				if err = repository.VacuumIfNeeded(dbConn, projectPath, reclaimProgress); err != nil {
					log.Printf("Failed to reclaim project archive space: %v", err)
				}
			}
			return nil
		}
		var beginErr error
		tx, beginErr = dbConn.Beginx()
		if beginErr != nil {
			return beginErr
		}
	}

	dataUrl := remoteUrl + "/data"
	req, err := http.NewRequest("POST", dataUrl, bytes.NewBuffer(compressedData))
	if err != nil {
		return err
	}
	req.Header.Set("Clustta-Agent", constants.USER_AGENT)
	auth_service.AttachBearerToken(req)

	client := &http.Client{Timeout: 5 * time.Minute}
	response, err := projecthttp.New(client).Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case 200:
		if err = markAssetDataSynced(tx, data); err != nil {
			return err
		}
		if metadataOnlyStorage {
			if err = repository.ClearSyncedChunkCache(tx); err != nil {
				return err
			}
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		if metadataOnlyStorage {
			if err = repository.VacuumIfNeeded(dbConn, projectPath, reclaimProgress); err != nil {
				log.Printf("Failed to reclaim project archive space: %v", err)
			}
		}
		return nil
	case 409:
		body, err := io.ReadAll(response.Body)
		if err != nil {
			return fmt.Errorf("failed to read conflict response: %w", err)
		}
		var result WriteResult
		if err := json.Unmarshal(body, &result); err != nil {
			return fmt.Errorf("failed to parse conflict response: %w", err)
		}
		return &SyncConflictError{Conflicts: result.Conflicts}
	default:
		body, err := io.ReadAll(response.Body)
		if err != nil {
			return err
		}
		return errors.New(string(body))
	}
}

func markAssetDataSynced(tx *sqlx.Tx, data ProjectData) error {
	syncTargets := map[string][]string{}
	for _, asset := range data.Assets {
		syncTargets["asset"] = append(syncTargets["asset"], asset.Id)
	}
	for _, checkpoint := range data.AssetCheckpoints {
		syncTargets["asset_checkpoint"] = append(
			syncTargets["asset_checkpoint"],
			checkpoint.Id,
		)
	}
	for _, collection := range data.Collections {
		syncTargets["collection"] = append(syncTargets["collection"], collection.Id)
	}
	for table, ids := range syncTargets {
		if err := utils.SetRowsSynced(tx, table, ids); err != nil {
			return err
		}
	}
	return nil
}
