package commands

import (
	"clustta/internal/agent/planning"
	"clustta/internal/agent/scope"
	"clustta/internal/auth_service"
	"clustta/internal/projectactivity"

	"github.com/jmoiron/sqlx"
)

type PlanActivity struct {
	actorID     string
	assets      projectactivity.AssetActivitySnapshot
	collections projectactivity.CollectionAssignments
}

func CapturePlanActivity(tx *sqlx.Tx, plan planning.Plan) (PlanActivity, error) {
	var snapshot PlanActivity
	local, err := projectactivity.IsLocal(tx)
	if err != nil || !local {
		return snapshot, err
	}
	assets, collections := []string{}, []string{}
	for _, change := range plan.Changes {
		if !change.Valid {
			continue
		}
		switch change.Entity.Type {
		case scope.TypeAsset:
			assets = append(assets, change.Entity.ID)
		case scope.TypeCollection:
			collections = append(collections, change.Entity.ID)
		}
	}
	if len(assets) == 0 && len(collections) == 0 {
		return snapshot, nil
	}
	actor, err := auth_service.GetActiveUser()
	if err != nil {
		return snapshot, err
	}
	snapshot.actorID = actor.Id
	snapshot.assets = projectactivity.CaptureAssetIDs(tx, assets)
	if err := snapshot.assets.Err(); err != nil {
		return snapshot, err
	}
	snapshot.collections, err = projectactivity.CaptureCollections(tx, collections)
	return snapshot, err
}

func (snapshot PlanActivity) Record(tx *sqlx.Tx) error {
	if snapshot.actorID == "" {
		return nil
	}
	if _, err := projectactivity.RecordActivity(tx, snapshot.actorID, "", snapshot.assets); err != nil {
		return err
	}
	return snapshot.collections.Record(tx, snapshot.actorID, "")
}
