package services

import (
	"context"

	"clustta/internal/auth_service"
	projectindex "clustta/internal/project_index"
	"clustta/internal/repository/sync_service/update"
	"clustta/internal/transfer"
	"clustta/internal/utils"
)

// GetReplicaConflicts returns unresolved background replica conflicts for the active account.
func (s *SyncService) GetReplicaConflicts(projectPath string) ([]update.ReplicaConflictItem, error) {
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return nil, err
	}
	canonical, err := transfer.CanonicalProject(projectPath)
	if err != nil {
		return nil, err
	}
	dbConn, err := utils.OpenDbReadOnly(canonical)
	if err != nil {
		return nil, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return update.ListConflicts(context.Background(), tx, user.Id)
}

// ResolveReplicaConflict resolves one conflict with choice "keep_local" or "use_remote".
func (s *SyncService) ResolveReplicaConflict(projectPath, scope, entityID, choice string) error {
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return err
	}
	canonical, err := transfer.CanonicalProject(projectPath)
	if err != nil {
		return err
	}
	ctx := context.Background()
	release, err := transfer.Write(ctx, canonical)
	if err != nil {
		return err
	}
	defer release()

	dbConn, err := utils.OpenDb(canonical)
	if err != nil {
		return err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	projectID, err := utils.GetProjectId(tx)
	if err != nil {
		return err
	}
	if err := update.ResolveConflict(ctx, tx, user.Id, projectID, scope, entityID, choice); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	projectindex.NotifyPowerSearchChanged()
	defaultReplicaCoordinator.emit(replicaUpdatedEvent, map[string]any{
		"project_path": canonical,
		"project_id":   projectID,
	})
	return nil
}

// ResolveAllReplicaConflicts resolves every conflict for the active account with one choice.
func (s *SyncService) ResolveAllReplicaConflicts(projectPath, choice string) (int, error) {
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return 0, err
	}
	canonical, err := transfer.CanonicalProject(projectPath)
	if err != nil {
		return 0, err
	}
	ctx := context.Background()
	release, err := transfer.Write(ctx, canonical)
	if err != nil {
		return 0, err
	}
	defer release()

	dbConn, err := utils.OpenDb(canonical)
	if err != nil {
		return 0, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	projectID, err := utils.GetProjectId(tx)
	if err != nil {
		return 0, err
	}
	count, err := update.ResolveAllConflicts(ctx, tx, user.Id, projectID, choice)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if count > 0 {
		projectindex.NotifyPowerSearchChanged()
		defaultReplicaCoordinator.emit(replicaUpdatedEvent, map[string]any{
			"project_path": canonical,
			"project_id":   projectID,
		})
	}
	return count, nil
}
