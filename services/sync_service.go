package services

import (
	"clustta/internal/auth_service"
	"clustta/internal/error_service"
	"clustta/internal/project_index"
	"clustta/internal/repository"
	"clustta/internal/repository/sync_service"
	"clustta/internal/repository/sync_service/update"
	"clustta/internal/settings"
	"clustta/internal/transfer"
	"clustta/internal/utils"
	"clustta/output"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type SyncService struct{}

const (
	projectDownloadOperation   = "project-download"
	downloadPhasePreparing     = "preparing"
	downloadPhaseReceiving     = "receiving"
	downloadPhaseCompleted     = "completed"
	downloadTransferPercentage = 98
)

func (s *SyncService) CancelSync() {
	mu.Lock()
	if cancel != nil {
		cancel()
	}
	mu.Unlock()
}

func (s *SyncService) CloneProject(projectUri, studioName, workingDir string, syncOptions sync_service.SyncOptions) error {
	defer reset() // Ensure context is reset when we're done

	ctx := getContext()
	if ctx.Err() != nil {
		return errors.New("cancelled")
	}

	app := application.Get()
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}

	var projectName string
	if utils.IsValidURL(projectUri) {
		projectName = path.Base(projectUri)
	} else if utils.FileExists(projectUri) {
		projectName = strings.Split(filepath.Base(projectUri), ".")[0]
	}

	// Personal projects store .clst files in ProjectsDir; other studios use SharedProjectsDir/studioName
	var studioProjectsDir string
	if studioName == "Personal" {
		projectsDir, err := settings.GetProjectDirectory()
		if err != nil {
			return err
		}
		studioProjectsDir = projectsDir
	} else {
		sharedDir, err := settings.GetSharedProjectDirectory()
		if err != nil {
			return err
		}
		studioProjectsDir = filepath.Join(sharedDir, studioName)
	}

	if err := os.MkdirAll(studioProjectsDir, os.ModePerm); err != nil {
		return err
	}
	projectPath := filepath.Join(studioProjectsDir, projectName) + ".clst"
	releaseSearch := projectindex.BeginSearchSourceMutation(projectPath)
	defer releaseSearch()
	canonicalProject, err := transfer.CanonicalProject(projectPath)
	if err != nil {
		return err
	}
	releaseTransfer, err := transfer.Exclusive(canonicalProject)
	if err != nil {
		return err
	}
	defer releaseTransfer()
	releaseDestination, err := transfer.ReserveDestination(canonicalProject, workingDir)
	if err != nil {
		return err
	}
	defer releaseDestination()

	if _, err := os.Stat(workingDir); os.IsNotExist(err) {
		err = os.MkdirAll(workingDir, os.ModePerm)
		if err != nil {
			return err
		}
	}

	// Create buffered channels to prevent blocking
	errChan := make(chan error, 1)
	progressChan := make(chan output.ProgressReport, 10)
	progressDone := make(chan struct{})
	defer func() {
		close(progressChan)
		<-progressDone
	}()
	downloadTitle := fmt.Sprintf("Downloading %s Project", projectName)

	// Start progress update goroutine
	go func() {
		defer close(progressDone)
		for {
			select {
			case <-ctx.Done():
				return // Exit immediately on cancellation
			case progress, ok := <-progressChan:
				if !ok {
					return
				}
				app.Event.Emit("progress-update", progress)
			}
		}
	}()

	// Initial progress
	select {
	case <-ctx.Done():
		return errors.New("cancelled")
	case progressChan <- output.ProgressReport{
		Title:         downloadTitle,
		Message:       "Preparing project",
		Operation:     projectDownloadOperation,
		Phase:         downloadPhasePreparing,
		Percentage:    0,
		Current:       1,
		Total:         1,
		OperationType: "write", // Sync operations modify database
	}:
	}

	callBack := func(current int, total int, message string, extraMessage string) {
		if ctx.Err() != nil {
			return
		}
		percentage := 0.0
		if total > 0 {
			percentage = min(max(float64(current)/float64(total), 0), 1) * downloadTransferPercentage
		}
		select {
		case <-ctx.Done():
			return
		case progressChan <- output.ProgressReport{
			Title:         downloadTitle,
			Operation:     projectDownloadOperation,
			Phase:         downloadPhaseReceiving,
			Message:       message,
			Percentage:    percentage,
			Current:       1,
			Total:         1,
			ExtraMessage:  extraMessage,
			OperationType: "write",
		}:
		default: // Skip progress update if channel is full
		}
	}

	// Push data with cancellation
	cloneDone := make(chan struct{})
	go func() {
		defer close(cloneDone)
		err := sync_service.CloneProject(ctx, projectUri, projectPath, studioName, workingDir, user, syncOptions, callBack)
		if ctx.Err() == nil { // Only send error if not cancelled
			errChan <- err
		}
	}()

	select {
	case err = <-errChan:
		if err != nil {
			if utils.FileExists(projectPath) {
				journal := projectPath + "-journal"
				err := os.Remove(projectPath)
				if err != nil {
					return err
				}
				if utils.FileExists(journal) {
					err = os.Remove(journal)
					if err != nil {
						return err
					}
				}
			}
			return err
		}
	case <-ctx.Done():
		<-cloneDone
		if utils.FileExists(projectPath) {
			journal := projectPath + "-journal"
			err := os.Remove(projectPath)
			if err != nil {
				return err
			}
			if utils.FileExists(journal) {
				err = os.Remove(journal)
				if err != nil {
					return err
				}
			}

		}
		return errors.New("cancelled")
	}

	progress := output.ProgressReport{
		Title:         downloadTitle,
		Message:       "Download complete",
		Operation:     projectDownloadOperation,
		Phase:         downloadPhaseCompleted,
		Percentage:    100,
		Current:       1,
		Total:         1,
		OperationType: "write",
	}
	// Queue completion behind transfer updates so stale progress cannot restart the UI.
	select {
	case progressChan <- progress:
	case <-ctx.Done():
	}
	projectInfo, infoErr := repository.GetProjectInfo(projectPath, user)
	if infoErr == nil {
		registerProjectInIndex(projectInfo, studioName, user.Id)
	} else {
		log.Printf("Failed to index cloned project %s: %v", projectPath, infoErr)
	}
	return nil
}

func (s *SyncService) SyncData(projectPath, remoteURL string, pullChunk bool, syncOptions sync_service.SyncOptions) error {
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
	activeUser, err := auth_service.GetActiveUser()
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
				app.Event.Emit("progress-update", progress)
			}
		}
	}()

	// Initial progress
	select {
	case <-ctx.Done():
		return errors.New("operation cancelled")
	case progressChan <- output.ProgressReport{
		Title:      "Syncing",
		Message:    "Sending",
		Percentage: 0,
		Current:    1,
		Total:      2,
	}:
	}

	pushCallBack := func(current int, total int, message string, extraMessage string) {
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case progressChan <- output.ProgressReport{
			Title:        "Syncing",
			Message:      message,
			Percentage:   (float64(current) / float64(total) * 99),
			Current:      1,
			Total:        2,
			ExtraMessage: extraMessage,
		}:
		default: // Skip progress update if channel is full
		}
	}

	// Push data with cancellation
	pushDone := make(chan struct{})
	go func() {
		defer close(pushDone)
		err := sync_service.PushData(ctx, projectPath, remoteURL, activeUser.Id, pushCallBack)
		if ctx.Err() == nil { // Only send error if not cancelled
			errChan <- err
		}
	}()

	// Wait for push completion or cancellation
	select {
	case err = <-errChan:
		<-pushDone
		if err != nil {
			// Check if it's a sync conflict error
			if conflictErr, ok := err.(*sync_service.SyncConflictError); ok {
				close(progressChan)
				// Emit conflict event to frontend with details
				app.Event.Emit("sync-conflict", map[string]interface{}{
					"projectPath": projectPath,
					"remoteURL":   remoteURL,
					"conflicts":   conflictErr.Conflicts,
				})
				return errors.New("sync_conflict")
			}

			if errors.Is(err, syscall.ECONNREFUSED) {
				println(err.Error())
				return errors.New("syncing failed, connection refused")
			}
			return err
		}
	case <-ctx.Done():
		<-pushDone
		close(progressChan) // Stop progress updates
		return errors.New("cancelled")
	}

	select {
	case <-ctx.Done():
		return errors.New("operation cancelled")
	case progressChan <- output.ProgressReport{
		Title:      "Syncing",
		Message:    "Receiving",
		Percentage: 0,
		Current:    2,
		Total:      2,
	}:
	}

	pullCallBack := func(current int, total int, message string, extraMessage string) {
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case progressChan <- output.ProgressReport{
			Title:        "Syncing",
			Message:      message,
			Percentage:   (float64(current) / float64(total) * 99),
			Current:      2,
			Total:        2,
			ExtraMessage: extraMessage,
		}:
		default: // Skip progress update if channel is full
		}
	}

	// Signal start of pull operation
	select {
	case <-ctx.Done():
		close(progressChan)
		return errors.New("sync operation cancelled before pull")
	case progressChan <- output.ProgressReport{
		Message:    "Receiving",
		Current:    2,
		Total:      2,
		Percentage: 0,
	}:
	}

	// Pull data with cancellation
	pullDone := make(chan struct{})
	go func() {
		defer close(pullDone)
		err := sync_service.PullData(ctx, projectPath, remoteURL, activeUser.Id, pullChunk, syncOptions, pullCallBack)
		if errors.Is(err, sync_service.ErrProtectedLocalState) && replicaSyncEnabled(remoteURL) {
			err = update.UpdateProject(ctx, projectPath, remoteURL, activeUser.Id)
		}
		if ctx.Err() == nil { // Only send error if not cancelled
			errChan <- err
		}
	}()

	// Wait for pull completion or cancellation
	select {
	case err = <-errChan:
		<-pullDone
		if err != nil {
			if errors.Is(err, syscall.ECONNREFUSED) {
				return errors.New("syncing failed, connection refused")
			}
			return err
		}
	case <-ctx.Done():
		<-pullDone
		close(progressChan) // Stop progress updates
		return errors.New("cancelled")
	}

	bumpReplicaGenerationForPath(projectPath, activeUser.Id)

	// Final progress update
	select {
	case <-ctx.Done():
		return errors.New("sync operation cancelled during completion")
	case progressChan <- output.ProgressReport{
		Message:    "Completing Sync",
		Current:    2,
		Total:      2,
		Percentage: 100,
	}:
	}

	close(progressChan)
	return nil
}

func (s *SyncService) PullLatestCheckpoints(projectPath, remoteURL string) error {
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
	activeUser, err := auth_service.GetActiveUser()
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
				app.Event.Emit("progress-update", progress)
			}
		}
	}()

	// Initial progress
	select {
	case <-ctx.Done():
		return errors.New("operation cancelled")
	case progressChan <- output.ProgressReport{
		Title:      "Syncing",
		Message:    "Sending",
		Percentage: 0,
		Current:    1,
		Total:      1,
	}:
	}

	pullCallBack := func(current int, total int, message string, extraMessage string) {
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case progressChan <- output.ProgressReport{
			Title:        "Downloading Latest Checkpoints",
			Message:      message,
			Percentage:   (float64(current) / float64(total) * 99),
			Current:      1,
			Total:        1,
			ExtraMessage: extraMessage,
		}:
		default: // Skip progress update if channel is full
		}
	}

	// Signal start of pull operation
	select {
	case <-ctx.Done():
		close(progressChan)
		return errors.New("sync operation cancelled before pull")
	case progressChan <- output.ProgressReport{
		Message:    "Receiving",
		Current:    1,
		Total:      1,
		Percentage: 0,
	}:
	}

	// Pull data with cancellation
	pullDone := make(chan struct{})
	go func() {
		defer close(pullDone)
		err := sync_service.PullLatestCheckpoints(ctx, projectPath, remoteURL, activeUser.Id, pullCallBack)
		if ctx.Err() == nil { // Only send error if not cancelled
			errChan <- err
		}
	}()

	// Wait for pull completion or cancellation
	select {
	case err = <-errChan:
		<-pullDone
		if err != nil {
			if errors.Is(err, syscall.ECONNREFUSED) {
				return errors.New("syncing failed, connection refused")
			}
			return err
		}
	case <-ctx.Done():
		<-pullDone
		close(progressChan) // Stop progress updates
		return errors.New("cancelled")
	}

	bumpReplicaGenerationForPath(projectPath, activeUser.Id)

	// Final progress update
	select {
	case <-ctx.Done():
		return errors.New("sync operation cancelled during completion")
	case progressChan <- output.ProgressReport{
		Message:    "Completing Sync",
		Current:    1,
		Total:      1,
		Percentage: 100,
	}:
	}

	close(progressChan)
	return nil
}

// UpdateProject performs a non-destructive background merge of the remote
// project state into the local database. Unlike PullData it does not drop
// tables, does not pull chunks, does not emit progress events, and is safe
// to call while the project has unsynced local rows: mtime-gated upserts
// preserve any local row whose mtime is newer than the server's. Intended
// for polling on a token mismatch, behind the UseUpdateSync experimental
// flag.
func (s *SyncService) UpdateProject(projectPath string, remoteURL string) error {
	err := UpdateProjectContext(context.Background(), projectPath, remoteURL)
	if err != nil {
		if errors.Is(err, syscall.ECONNREFUSED) {
			return errors.New("syncing failed, connection refused")
		}
		return err
	}
	return nil
}

func bumpReplicaGenerationForPath(projectPath, accountID string) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return
	}
	defer tx.Rollback()
	projectID, err := utils.GetProjectId(tx)
	if err != nil || projectID == "" {
		return
	}
	if err := update.BumpReplicaGeneration(tx, accountID, projectID); err != nil {
		return
	}
	_ = tx.Commit()
}

func (s *SyncService) PullData(projectPath string, remoteURL string, pullChunk bool, syncOptions sync_service.SyncOptions) error {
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

	activeUser, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}
	progress := output.ProgressReport{
		Title:      "Syncing",
		Message:    "Receiving",
		Percentage: 0,
		Current:    1,
		Total:      1,
	}
	app.Event.Emit("progress-update", progress)

	pullCallBack := func(current int, total int, message string, extraMessage string) {
		progress := output.ProgressReport{
			Title:        progress.Title,
			Message:      message,
			Percentage:   (float64(current) / float64(total) * 99),
			Current:      1,
			Total:        1,
			ExtraMessage: extraMessage,
		}
		app.Event.Emit("progress-update", progress)
	}
	err = sync_service.PullData(ctx, projectPath, remoteURL, activeUser.Id, pullChunk, syncOptions, pullCallBack)
	if errors.Is(err, sync_service.ErrProtectedLocalState) && replicaSyncEnabled(remoteURL) {
		err = update.UpdateProject(ctx, projectPath, remoteURL, activeUser.Id)
	}
	if err != nil {
		if errors.Is(err, syscall.ECONNREFUSED) {
			return errors.New("syncing failed, connection refused")
		}
		return err
	}
	bumpReplicaGenerationForPath(projectPath, activeUser.Id)

	progress.Message = "Completing Sync"
	progress.Current = 1
	progress.Percentage = 100
	app.Event.Emit("progress-update", progress)
	return nil
}

func (s *SyncService) PushCheckpoints(projectPath string, remoteURL string, pullChunk bool, syncOptions sync_service.SyncOptions) error {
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

	activeUser, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}
	progress := output.ProgressReport{
		Title:      "Sending",
		Message:    "Sending",
		Percentage: 0,
		Current:    1,
		Total:      1,
	}
	app.Event.Emit("progress-update", progress)

	pushCallBack := func(current int, total int, message string, extraMessage string) {

		progress := output.ProgressReport{
			Title:        progress.Title,
			Message:      message,
			Percentage:   (float64(current) / float64(total) * 99),
			Current:      1,
			Total:        1,
			ExtraMessage: extraMessage,
		}
		app.Event.Emit("progress-update", progress)
	}
	err = sync_service.PushData(ctx, projectPath, remoteURL, activeUser.Id, pushCallBack)
	if err != nil {
		if errors.Is(err, syscall.ECONNREFUSED) {
			return errors.New("pushing failed, connection refused")
		}
		if ctx.Err() != nil {
			return errors.New("upload cancelled")
		}
		return errors.New("pushing failed, check your connection")
	}

	progress.Message = "Completing Sync"
	progress.Current = 1
	progress.Percentage = 100
	app.Event.Emit("progress-update", progress)
	return nil
}

func (s *SyncService) DownloadCheckpoint(projectPath, remoteURL, checkpointId string) error {
	action, err := beginTransfer(context.Background(), projectPath, "checkpoint", "Downloading checkpoint")
	if err != nil {
		return err
	}
	err = action.prepareAndWait(nil, "", checkpointId)
	if err == nil {
		err = action.downloadCheckpoint(remoteURL, checkpointId)
	}
	action.finish(err)
	return err
}

func (s *SyncService) IsUnsynced(projectPath string) (bool, error) {
	if !utils.FileExists(projectPath) {
		return false, error_service.ErrProjectNotFound
	}

	dbConn, err := utils.OpenDbReadOnly(projectPath)
	if err != nil {
		return false, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	isUnsynced, err := sync_service.IsUnsynced(tx)
	if err != nil {
		return false, err
	}
	return isUnsynced, nil
}

// ResolveConflicts resolves sync conflicts by remapping local IDs to match server IDs.
// This should be called after the user accepts the conflict resolution in the UI.
// Accepts conflicts as a JSON string since Wails binding may have issues with complex slice types.
func (s *SyncService) ResolveConflicts(projectPath string, conflictsJSON string) error {
	if !utils.FileExists(projectPath) {
		return error_service.ErrProjectNotFound
	}

	// Parse the JSON string into []ConflictInfo
	var conflicts []sync_service.ConflictInfo
	if err := json.Unmarshal([]byte(conflictsJSON), &conflicts); err != nil {
		return fmt.Errorf("failed to parse conflicts JSON: %w", err)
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

	err = sync_service.ResolveConflicts(tx, conflicts)
	if err != nil {
		return fmt.Errorf("failed to resolve conflicts: %w", err)
	}

	err = tx.Commit()
	if err != nil {
		return fmt.Errorf("failed to commit conflict resolution: %w", err)
	}

	return nil
}

// GetPendingChanges returns a lightweight summary of all unsynced changes in the project.
// Used by the ChangeLog pane to display pending changes without loading full row data.
func (s *SyncService) GetPendingChanges(projectPath string) (sync_service.ChangeSummary, error) {
	if !utils.FileExists(projectPath) {
		return sync_service.ChangeSummary{}, error_service.ErrProjectNotFound
	}

	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return sync_service.ChangeSummary{}, err
	}
	defer dbConn.Close()

	tx, err := dbConn.Beginx()
	if err != nil {
		return sync_service.ChangeSummary{}, err
	}
	defer tx.Rollback()

	summary, err := sync_service.LoadChangeSummary(tx)
	if err != nil {
		return sync_service.ChangeSummary{}, err
	}
	return summary, nil
}

// DiscardAssetDependencyChange restores one dependency edge from the replica baseline or remote state.
func (s *SyncService) DiscardAssetDependencyChange(projectPath, remoteURL, edgeID string) error {
	return s.DiscardChanges(projectPath, remoteURL, []string{edgeID}, "asset_dependency")
}

// DiscardTagChange restores one project tag from the replica baseline or remote state.
func (s *SyncService) DiscardTagChange(projectPath, remoteURL, tagID string) error {
	return s.DiscardChanges(projectPath, remoteURL, []string{tagID}, "tag")
}

// DiscardChanges reverts specific items to their last-synced replica baseline, falling
// back to a remote snapshot fetch when no replica baseline is available.
func (s *SyncService) DiscardChanges(projectPath, remoteURL string, itemIds []string, itemType string) error {
	releaseTransfer, admissionErr := transfer.Exclusive(projectPath)
	if admissionErr != nil {
		return admissionErr
	}
	defer releaseTransfer()

	if !utils.FileExists(projectPath) {
		return error_service.ErrProjectNotFound
	}

	activeUser, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}

	if handled, err := discardFromBaselineTx(projectPath, activeUser.Id, itemType, itemIds); handled || err != nil {
		return err
	}

	serverData, err := sync_service.FetchData(remoteURL, activeUser.Id)
	if err != nil {
		return fmt.Errorf("failed to fetch server data: %w", err)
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

	for _, itemID := range itemIds {
		if err = sync_service.DiscardSingleItem(tx, serverData, itemType, itemID); err != nil {
			return fmt.Errorf("failed to discard changes for %s %q: %w", itemType, itemID, err)
		}
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit discard: %w", err)
	}
	return nil
}

func discardFromBaselineTx(projectPath, userID, itemType string, itemIds []string) (bool, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return false, err
	}
	defer dbConn.Close()

	tx, err := dbConn.Beginx()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	projectID, err := utils.GetProjectId(tx)
	if err != nil {
		return false, err
	}
	for _, itemID := range itemIds {
		err = update.DiscardItemFromBaseline(context.Background(), tx, userID, projectID, itemType, itemID)
		if errors.Is(err, update.ErrNoBaseline) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("failed to discard changes for %s %q: %w", itemType, itemID, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return false, fmt.Errorf("failed to commit discard: %w", err)
	}
	return true, nil
}

// DiscardAllChanges reverts all unsynced changes to the server state.
// This replaces the nuclear PullData(force=true) approach with selective replacement.
func (s *SyncService) DiscardAllChanges(projectPath, remoteURL string) error {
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
	emitProgress := func(message string, pct float64, current, total int) {
		if app == nil {
			return
		}
		app.Event.Emit("progress-update", output.ProgressReport{
			Title:      "Discarding Changes",
			Message:    message,
			Percentage: pct,
			Current:    current,
			Total:      total,
		})
	}
	fail := func(err error) error {
		emitProgress("", 0, 0, 0)
		return err
	}

	if !utils.FileExists(projectPath) {
		return fail(error_service.ErrProjectNotFound)
	}

	activeUser, err := auth_service.GetActiveUser()
	if err != nil {
		return fail(err)
	}

	emitProgress("Fetching remote state", 15, 1, 2)

	if replicaSyncEnabled(remoteURL) {
		_, err = update.DiscardAndSyncSnapshot(
			ctx,
			projectPath,
			remoteURL,
			activeUser.Id,
			auth_service.GetActiveBearerToken(),
		)
		if err == nil {
			emitProgress("Complete", 100, 2, 2)
			return nil
		}
		if !errors.Is(err, update.ErrUnsupportedRoute) {
			if errors.Is(err, context.Canceled) {
				return fail(errors.New("cancelled"))
			}
			return fail(fmt.Errorf("failed to discard all changes: %w", err))
		}
	}

	serverData, err := sync_service.FetchData(remoteURL, activeUser.Id)
	if err != nil {
		return fail(fmt.Errorf("failed to fetch server data: %w", err))
	}

	emitProgress("Reverting local changes", 70, 2, 2)

	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return fail(err)
	}
	defer dbConn.Close()

	tx, err := dbConn.Beginx()
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback()

	err = sync_service.DiscardAllChanges(tx, serverData)
	if err != nil {
		return fail(fmt.Errorf("failed to discard all changes: %w", err))
	}
	if projectID, idErr := utils.GetProjectId(tx); idErr == nil && projectID != "" {
		if err = update.ClearReplicaLocalState(tx, activeUser.Id, projectID); err != nil {
			return fail(fmt.Errorf("failed to clear replica state: %w", err))
		}
	}

	err = tx.Commit()
	if err != nil {
		return fail(fmt.Errorf("failed to commit discard all: %w", err))
	}
	emitProgress("Complete", 100, 2, 2)
	return nil
}

// SyncAsset pushes a single asset and its checkpoints (including chunks and previews) to the server.
func (s *SyncService) SyncAsset(projectPath, remoteURL, assetId string) error {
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
	activeUser, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}

	errChan := make(chan error, 1)
	progressChan := make(chan output.ProgressReport, 10)

	// Progress update goroutine
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case progress, ok := <-progressChan:
				if !ok {
					return
				}
				app.Event.Emit("progress-update", progress)
			}
		}
	}()

	// Initial progress
	select {
	case <-ctx.Done():
		return errors.New("operation cancelled")
	case progressChan <- output.ProgressReport{
		Title:      "Syncing Asset",
		Message:    "Sending",
		Percentage: 0,
		Current:    1,
		Total:      1,
	}:
	}

	pushCallback := func(current int, total int, message string, extraMessage string) {
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case progressChan <- output.ProgressReport{
			Title:        "Syncing Asset",
			Message:      message,
			Percentage:   (float64(current) / float64(total) * 99),
			Current:      1,
			Total:        1,
			ExtraMessage: extraMessage,
		}:
		default:
		}
	}

	go func() {
		err := sync_service.PushAssetData(projectPath, remoteURL, activeUser.Id, assetId, pushCallback)
		if ctx.Err() == nil {
			errChan <- err
		}
	}()

	select {
	case err = <-errChan:
		if err != nil {
			if conflictErr, ok := err.(*sync_service.SyncConflictError); ok {
				close(progressChan)
				app.Event.Emit("sync-conflict", map[string]interface{}{
					"projectPath": projectPath,
					"remoteURL":   remoteURL,
					"conflicts":   conflictErr.Conflicts,
				})
				return errors.New("sync_conflict")
			}
			close(progressChan)
			return err
		}
	case <-ctx.Done():
		close(progressChan)
		return errors.New("cancelled")
	}

	select {
	case <-ctx.Done():
		return errors.New("operation cancelled during completion")
	case progressChan <- output.ProgressReport{
		Title:      "Syncing Asset",
		Message:    "Complete",
		Percentage: 100,
		Current:    1,
		Total:      1,
	}:
	}

	close(progressChan)
	return nil
}
