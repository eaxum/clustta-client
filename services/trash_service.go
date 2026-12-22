package services

import (
	"clustta/internal/auth_service"
	"clustta/internal/base_service"
	"clustta/internal/repository"
	"clustta/internal/repository/models"
	"clustta/internal/utils"
	"fmt"

	"github.com/jmoiron/sqlx"
)

type RecycleItem struct {
	Name       string      `json:"name"`
	Type       string      `json:"type"`
	Id         string      `json:"id"`
	Extension  string      `json:"extension,omitempty"`
	ParentId   string      `json:"parent_id"`
	ParentName string      `json:"parent_name"`
	Data       interface{} `json:"data"`
	CanRestore bool        `json:"can_restore"`
}

type TrashService struct{}

const (
	trashItemAsset      = "asset"
	trashItemCollection = "collection"
	trashItemCheckpoint = "asset_checkpoint"
	trashItemTemplate   = "template"
)

type trashRestoreAuthorizer struct {
	user                    models.User
	role                    models.Role
	modifiableCollectionIDs map[string]struct{}
}

func newTrashRestoreAuthorizer(tx *sqlx.Tx) (trashRestoreAuthorizer, error) {
	activeUser, err := auth_service.GetActiveUser()
	if err != nil {
		return trashRestoreAuthorizer{}, err
	}
	user, err := repository.GetUser(tx, activeUser.Id)
	if err != nil {
		return trashRestoreAuthorizer{}, err
	}
	role, err := repository.GetRole(tx, user.RoleId)
	if err != nil {
		return trashRestoreAuthorizer{}, err
	}
	modifiableCollectionIDs := map[string]struct{}{}
	if !role.ProjectWideScope {
		modifiableCollectionIDs, err = repository.GetUserCanModifyCollectionIds(tx, user.Id)
		if err != nil {
			return trashRestoreAuthorizer{}, err
		}
	}
	return trashRestoreAuthorizer{
		user:                    user,
		role:                    role,
		modifiableCollectionIDs: modifiableCollectionIDs,
	}, nil
}

func (a trashRestoreAuthorizer) hasAssetScope(asset models.Asset) bool {
	if a.role.ProjectWideScope || asset.AssigneeId == a.user.Id {
		return true
	}
	_, allowed := a.modifiableCollectionIDs[asset.CollectionId]
	return allowed
}

func (a trashRestoreAuthorizer) canRestore(tx *sqlx.Tx, itemType, id string) (bool, error) {
	switch itemType {
	case trashItemAsset:
		asset, err := repository.GetAsset(tx, id)
		if err != nil {
			return false, err
		}
		return a.role.UpdateAsset && a.hasAssetScope(asset), nil
	case trashItemCollection:
		if !a.role.UpdateCollection {
			return false, nil
		}
		if a.role.ProjectWideScope {
			return true, nil
		}
		_, allowed := a.modifiableCollectionIDs[id]
		return allowed, nil
	case trashItemCheckpoint:
		if !a.role.CreateCheckpoint {
			return false, nil
		}
		checkpoint, err := repository.GetCheckpoint(tx, id)
		if err != nil {
			return false, err
		}
		asset, err := repository.GetAsset(tx, checkpoint.AssetId)
		if err != nil {
			return false, err
		}
		return a.hasAssetScope(asset), nil
	case trashItemTemplate:
		return a.role.UpdateTemplate, nil
	default:
		return false, fmt.Errorf("unsupported trash item type %q", itemType)
	}
}

func (a trashRestoreAuthorizer) authorize(tx *sqlx.Tx, itemType, id string) error {
	allowed, err := a.canRestore(tx, itemType, id)
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("user cannot restore %s outside accessible scope or without update permission", itemType)
	}
	return nil
}

// Retrieves all deleted items from project database including collections, templates, assets, and checkpoints
func (t *TrashService) GetTrashs(projectPath string) ([]RecycleItem, error) {
	dbConn, err := sqlx.Connect("sqlite3", projectPath)
	if err != nil {
		return []RecycleItem{}, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return []RecycleItem{}, err
	}
	defer tx.Rollback()
	authorizer, err := newTrashRestoreAuthorizer(tx)
	if err != nil {
		return []RecycleItem{}, err
	}

	recycleItems := []RecycleItem{}

	collections, err := repository.GetDeletedCollections(tx)
	if err != nil {
		return []RecycleItem{}, err
	}
	for _, collection := range collections {
		canRestore, err := authorizer.canRestore(tx, trashItemCollection, collection.Id)
		if err != nil {
			return []RecycleItem{}, err
		}
		recycleItem := RecycleItem{
			Name:       collection.Name,
			Type:       trashItemCollection,
			Id:         collection.Id,
			CanRestore: canRestore,
		}
		recycleItems = append(recycleItems, recycleItem)

	}

	//template
	templates, err := repository.GetDeletedTemplates(tx)
	if err != nil {
		return []RecycleItem{}, err
	}
	for _, template := range templates {
		canRestore, err := authorizer.canRestore(tx, trashItemTemplate, template.Id)
		if err != nil {
			return []RecycleItem{}, err
		}
		recycleItem := RecycleItem{
			Name:       template.Name,
			Type:       trashItemTemplate,
			Id:         template.Id,
			Extension:  template.Extension,
			CanRestore: canRestore,
		}
		recycleItems = append(recycleItems, recycleItem)

	}

	//asset

	assets, err := repository.GetDeletedAssets(tx)
	if err != nil {
		return []RecycleItem{}, err
	}
	for _, asset := range assets {
		canRestore, err := authorizer.canRestore(tx, trashItemAsset, asset.Id)
		if err != nil {
			return []RecycleItem{}, err
		}
		recycleItem := RecycleItem{
			Name:       asset.Name,
			Type:       trashItemAsset,
			Id:         asset.Id,
			Extension:  asset.Extension,
			ParentId:   asset.CollectionId,
			ParentName: asset.CollectionName,
			CanRestore: canRestore,
		}
		recycleItems = append(recycleItems, recycleItem)

	}

	assetCheckpoints, err := repository.GetDeletedCheckpoints(tx)
	if err != nil {
		return []RecycleItem{}, err
	}
	for _, assetCheckpoint := range assetCheckpoints {
		canRestore, err := authorizer.canRestore(tx, trashItemCheckpoint, assetCheckpoint.Id)
		if err != nil {
			return []RecycleItem{}, err
		}
		checkpointAsset, err := repository.GetAsset(tx, assetCheckpoint.AssetId)
		if err != nil {
			return []RecycleItem{}, err
		}
		checkpointName := fmt.Sprintf("%s %s", checkpointAsset.Name, assetCheckpoint.CreatedAt)
		recycleItem := RecycleItem{
			Name:       checkpointName,
			Type:       trashItemCheckpoint,
			Id:         assetCheckpoint.Id,
			ParentId:   assetCheckpoint.AssetId,
			ParentName: checkpointAsset.Name,
			CanRestore: canRestore,
		}
		recycleItems = append(recycleItems, recycleItem)

	}
	return recycleItems, nil
}

// Restores a deleted item by ID and type from the recycle bin
func (t *TrashService) Restore(projectPath, id, itemType string) error {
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
	authorizer, err := newTrashRestoreAuthorizer(tx)
	if err != nil {
		return err
	}
	if err = authorizer.authorize(tx, itemType, id); err != nil {
		return err
	}
	var activity localAssetActivity
	if itemType == trashItemAsset {
		activity, err = captureLocalAssetActivity(tx, []string{id})
		if err != nil {
			return err
		}
	}
	if err = base_service.Restore(tx, itemType, id); err != nil {
		return err
	}
	if err := activity.Record(tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return nil
}
