package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"clustta/internal/error_service"
	"clustta/internal/repository/models"
	"clustta/internal/utils"

	"github.com/jmoiron/sqlx"
)

type buildRequirement struct {
	assetId                  string
	checkpointId             string
	resolutionMode           string
	resolutionLabel          string
	dependencyEdgeId         string
	dependencyCollectionId   string
	dependencyCollectionName string
	requestedByAssetId       string
	path                     []string
}

type dependencyCollection struct {
	id   string
	name string
}

type dependencyCheckpoint struct {
	assetId string
	trashed bool
}

type dependencyBuildResolver struct {
	ctx                        context.Context
	tx                         *sqlx.Tx
	progress                   func(string, int, int)
	requirements               map[string][]buildRequirement
	visitState                 map[string]int
	orderedAssets              []string
	conflicts                  []models.DependencyBuildConflict
	edgesByAsset               map[string][]models.AssetDependencyEdge
	collectionsByAsset         map[string][]dependencyCollection
	assetIdsByCollection       map[string][]string
	childCollectionIds         map[string][]string
	latestCheckpointIdsByAsset map[string]string
	checkpointsById            map[string]dependencyCheckpoint
}

// ResolveDependencyBuildPlan freezes the dependency graph to exact checkpoints.
func ResolveDependencyBuildPlan(tx *sqlx.Tx, rootAssetId string) (models.DependencyBuildPlan, error) {
	return ResolveDependencyBuildPlanContext(context.Background(), tx, rootAssetId, nil)
}

// ResolveDependencyBuildPlanContext resolves a plan with cancellation and progress.
func ResolveDependencyBuildPlanContext(
	ctx context.Context,
	tx *sqlx.Tx,
	rootAssetId string,
	progress func(string, int, int),
) (models.DependencyBuildPlan, error) {
	return resolveDependencyPlan(ctx, tx, rootAssetId, true, progress)
}

// ResolveDependencyGraphPlan resolves checkpoints and conflicts without local readiness checks.
func ResolveDependencyGraphPlan(tx *sqlx.Tx, rootAssetId string) (models.DependencyGraphPlan, error) {
	plan, err := resolveDependencyPlan(context.Background(), tx, rootAssetId, false, nil)
	if err != nil {
		return models.DependencyGraphPlan{}, err
	}
	graphPlan := models.DependencyGraphPlan{
		Entries:   make([]models.DependencyGraphPlanEntry, 0, len(plan.Entries)),
		Conflicts: plan.Conflicts,
	}
	for _, entry := range plan.Entries {
		graphPlan.Entries = append(graphPlan.Entries, models.DependencyGraphPlanEntry{
			AssetId:          entry.AssetId,
			CheckpointId:     entry.CheckpointId,
			DependencyEdgeId: entry.DependencyEdgeId,
		})
	}
	return graphPlan, nil
}

func resolveDependencyPlan(
	ctx context.Context,
	tx *sqlx.Tx,
	rootAssetId string,
	checkBuildReadiness bool,
	progress func(string, int, int),
) (models.DependencyBuildPlan, error) {
	plan := models.DependencyBuildPlan{
		RootAssetId: rootAssetId,
		ResolvedAt:  utils.GetEpochTime(),
		Entries:     []models.DependencyBuildPlanEntry{},
		Warnings:    []string{},
		Conflicts:   []models.DependencyBuildConflict{},
	}
	var rootExists bool
	if err := tx.Get(&rootExists, "SELECT EXISTS(SELECT 1 FROM asset WHERE id = ?)", rootAssetId); err != nil {
		return plan, err
	}
	if !rootExists {
		return plan, error_service.ErrAssetNotFound
	}

	resolver := dependencyBuildResolver{
		ctx:                        ctx,
		tx:                         tx,
		progress:                   progress,
		requirements:               map[string][]buildRequirement{},
		visitState:                 map[string]int{},
		conflicts:                  []models.DependencyBuildConflict{},
		edgesByAsset:               map[string][]models.AssetDependencyEdge{},
		collectionsByAsset:         map[string][]dependencyCollection{},
		assetIdsByCollection:       map[string][]string{},
		childCollectionIds:         map[string][]string{},
		latestCheckpointIdsByAsset: map[string]string{},
		checkpointsById:            map[string]dependencyCheckpoint{},
	}
	resolver.report("Resolving dependency graph", 1, 4)
	if err := resolver.preload(); err != nil {
		return plan, err
	}
	rootCheckpointId, err := resolver.latestCheckpointId(rootAssetId)
	if err != nil {
		return plan, err
	}
	resolver.addRequirement(buildRequirement{
		assetId:        rootAssetId,
		checkpointId:   rootCheckpointId,
		resolutionMode: DependencyResolutionFloating,
		path:           []string{rootAssetId},
	})
	if err = resolver.walkAsset(rootAssetId, []string{rootAssetId}); err != nil {
		return plan, err
	}

	plan.Conflicts = append(plan.Conflicts, resolver.conflicts...)
	resolver.report("Freezing checkpoint selections", 2, 4)
	for _, assetId := range resolver.orderedAssets {
		if err = resolver.checkCancelled(); err != nil {
			return plan, err
		}
		entry, conflicts, err := resolver.resolveAssetRequirements(assetId)
		if err != nil {
			return plan, err
		}
		plan.Conflicts = append(plan.Conflicts, conflicts...)
		if entry.CheckpointId != "" {
			plan.Entries = append(plan.Entries, entry)
		}
	}
	if checkBuildReadiness {
		resolver.report("Checking local files and downloads", 3, 4)
		if err = hydrateDependencyBuildEntries(ctx, tx, plan.Entries); err != nil {
			return plan, err
		}
	}
	plan.Fingerprint = buildPlanFingerprint(plan)
	resolver.report("Dependency plan ready", 4, 4)
	return plan, nil
}

func (r *dependencyBuildResolver) walkAsset(assetId string, path []string) error {
	if err := r.checkCancelled(); err != nil {
		return err
	}
	if r.visitState[assetId] == 1 {
		r.conflicts = append(r.conflicts, models.DependencyBuildConflict{
			AssetId: assetId,
			Paths:   [][]string{append([]string{}, path...)},
			Message: fmt.Sprintf("dependency cycle reaches asset %s", assetId),
		})
		return nil
	}
	if r.visitState[assetId] == 2 {
		return nil
	}
	r.visitState[assetId] = 1

	edges := r.edgesByAsset[assetId]
	for _, edge := range edges {
		dependencyPath := appendPath(path, edge.DependencyId)
		checkpointId := ""
		if edge.ResolvedCheckpointId != nil {
			checkpointId = *edge.ResolvedCheckpointId
		}
		r.addRequirement(buildRequirement{
			assetId:            edge.DependencyId,
			checkpointId:       checkpointId,
			resolutionMode:     edge.ResolutionMode,
			resolutionLabel:    dependencyResolutionLabel(edge),
			dependencyEdgeId:   edge.Id,
			requestedByAssetId: assetId,
			path:               dependencyPath,
		})
		if edge.ResolutionStatus != "ready" {
			r.conflicts = append(r.conflicts, models.DependencyBuildConflict{
				AssetId: edge.DependencyId,
				Paths:   [][]string{dependencyPath},
				Message: fmt.Sprintf("dependency edge %s cannot resolve: %s", edge.Id, edge.ResolutionStatus),
			})
		}
		if err := r.walkAsset(edge.DependencyId, dependencyPath); err != nil {
			return err
		}
	}

	for _, dependency := range r.collectionsByAsset[assetId] {
		if err := r.walkCollection(
			assetId,
			dependency.id,
			dependency.id,
			dependency.name,
			path,
			map[string]bool{},
		); err != nil {
			return err
		}
	}

	r.visitState[assetId] = 2
	r.orderedAssets = append(r.orderedAssets, assetId)
	return nil
}

func (r *dependencyBuildResolver) walkCollection(
	ownerAssetId string,
	collectionId string,
	dependencyCollectionId string,
	dependencyCollectionName string,
	path []string,
	visited map[string]bool,
) error {
	if err := r.checkCancelled(); err != nil {
		return err
	}
	if visited[collectionId] {
		return nil
	}
	visited[collectionId] = true

	for _, dependencyAssetId := range r.assetIdsByCollection[collectionId] {
		dependencyPath := appendPath(path, dependencyAssetId)
		checkpointId, err := r.latestCheckpointId(dependencyAssetId)
		if err != nil {
			return err
		}
		r.addRequirement(buildRequirement{
			assetId:                  dependencyAssetId,
			checkpointId:             checkpointId,
			resolutionMode:           DependencyResolutionFloating,
			dependencyCollectionId:   dependencyCollectionId,
			dependencyCollectionName: dependencyCollectionName,
			requestedByAssetId:       ownerAssetId,
			path:                     dependencyPath,
		})
		if err = r.walkAsset(dependencyAssetId, dependencyPath); err != nil {
			return err
		}
	}

	for _, childCollectionId := range r.childCollectionIds[collectionId] {
		if err := r.walkCollection(
			ownerAssetId,
			childCollectionId,
			dependencyCollectionId,
			dependencyCollectionName,
			path,
			visited,
		); err != nil {
			return err
		}
	}
	return nil
}

func (r *dependencyBuildResolver) resolveAssetRequirements(assetId string) (models.DependencyBuildPlanEntry, []models.DependencyBuildConflict, error) {
	requirements := r.requirements[assetId]
	conflicts := []models.DependencyBuildConflict{}
	validRequirements := []buildRequirement{}
	for _, requirement := range requirements {
		if requirement.checkpointId != "" {
			validRequirements = append(validRequirements, requirement)
		}
	}
	if len(validRequirements) == 0 {
		for _, requirement := range requirements {
			if requirement.dependencyEdgeId != "" {
				return models.DependencyBuildPlanEntry{}, conflicts, nil
			}
		}
		paths := make([][]string, 0, len(requirements))
		for _, requirement := range requirements {
			paths = append(paths, requirement.path)
		}
		conflicts = append(conflicts, models.DependencyBuildConflict{
			AssetId: assetId,
			Paths:   paths,
			Message: fmt.Sprintf("asset %s has no active checkpoint", assetId),
		})
		return models.DependencyBuildPlanEntry{}, conflicts, nil
	}

	selected := validRequirements[0]
	dependencyDepth := len(selected.path) - 1
	exactCheckpoints := map[string]bool{}
	for _, requirement := range validRequirements {
		depth := len(requirement.path) - 1
		if depth < dependencyDepth {
			dependencyDepth = depth
		}
		if requirement.resolutionMode == DependencyResolutionFloating {
			continue
		}
		exactCheckpoints[requirement.checkpointId] = true
		selected = requirement
	}
	if len(exactCheckpoints) > 1 {
		checkpointIds := make([]string, 0, len(exactCheckpoints))
		paths := make([][]string, 0, len(validRequirements))
		for checkpointId := range exactCheckpoints {
			checkpointIds = append(checkpointIds, checkpointId)
		}
		for _, requirement := range validRequirements {
			if requirement.resolutionMode != DependencyResolutionFloating {
				paths = append(paths, requirement.path)
			}
		}
		sort.Strings(checkpointIds)
		conflicts = append(conflicts, models.DependencyBuildConflict{
			AssetId:       assetId,
			CheckpointIds: checkpointIds,
			Paths:         paths,
			Message:       fmt.Sprintf("asset %s resolves to incompatible checkpoints", assetId),
		})
		return models.DependencyBuildPlanEntry{}, conflicts, nil
	}

	checkpoint, found := r.checkpointsById[selected.checkpointId]
	if !found || checkpoint.trashed || checkpoint.assetId != assetId {
		conflicts = append(conflicts, models.DependencyBuildConflict{
			AssetId:       assetId,
			CheckpointIds: []string{selected.checkpointId},
			Paths:         [][]string{selected.path},
			Message:       fmt.Sprintf("checkpoint %s is not active for asset %s", selected.checkpointId, assetId),
		})
		return models.DependencyBuildPlanEntry{}, conflicts, nil
	}
	entry := models.DependencyBuildPlanEntry{
		AssetId:                  assetId,
		CheckpointId:             selected.checkpointId,
		DependencyDepth:          dependencyDepth,
		ResolutionMode:           selected.resolutionMode,
		ResolutionLabel:          selected.resolutionLabel,
		DependencyEdgeId:         selected.dependencyEdgeId,
		DependencyCollectionId:   selected.dependencyCollectionId,
		DependencyCollectionName: selected.dependencyCollectionName,
		RequestedByAssetId:       selected.requestedByAssetId,
		ResolutionPath:           selected.path,
	}
	return entry, conflicts, nil
}

func (r *dependencyBuildResolver) latestCheckpointId(assetId string) (string, error) {
	return r.latestCheckpointIdsByAsset[assetId], nil
}

func (r *dependencyBuildResolver) addRequirement(requirement buildRequirement) {
	r.requirements[requirement.assetId] = append(r.requirements[requirement.assetId], requirement)
}

func (r *dependencyBuildResolver) preload() error {
	edges := []models.AssetDependencyEdge{}
	if err := r.tx.SelectContext(r.ctx, &edges, dependencyEdgeSelect+" ORDER BY de.asset_id, de.id"); err != nil {
		return err
	}
	for _, edge := range edges {
		r.edgesByAsset[edge.AssetId] = append(r.edgesByAsset[edge.AssetId], edge)
	}

	type collectionDependencyRow struct {
		AssetId string `db:"asset_id"`
		Id      string `db:"id"`
		Name    string `db:"name"`
	}
	collectionDependencies := []collectionDependencyRow{}
	if err := r.tx.SelectContext(r.ctx, &collectionDependencies, `
		SELECT cd.asset_id, c.id, c.name
		FROM collection_dependency cd
		JOIN collection c ON c.id = cd.dependency_id
		WHERE c.trashed = 0
		ORDER BY cd.asset_id, cd.id
	`); err != nil {
		return err
	}
	for _, dependency := range collectionDependencies {
		r.collectionsByAsset[dependency.AssetId] = append(
			r.collectionsByAsset[dependency.AssetId],
			dependencyCollection{id: dependency.Id, name: dependency.Name},
		)
	}

	type assetCollectionRow struct {
		Id           string `db:"id"`
		CollectionId string `db:"collection_id"`
	}
	assetCollections := []assetCollectionRow{}
	if err := r.tx.SelectContext(r.ctx, &assetCollections, `
		SELECT id, collection_id FROM asset WHERE trashed = 0 ORDER BY collection_id, id
	`); err != nil {
		return err
	}
	for _, asset := range assetCollections {
		r.assetIdsByCollection[asset.CollectionId] = append(r.assetIdsByCollection[asset.CollectionId], asset.Id)
	}

	type collectionParentRow struct {
		Id       string `db:"id"`
		ParentId string `db:"parent_id"`
	}
	collectionParents := []collectionParentRow{}
	if err := r.tx.SelectContext(r.ctx, &collectionParents, `
		SELECT id, parent_id FROM collection WHERE trashed = 0 ORDER BY parent_id, id
	`); err != nil {
		return err
	}
	for _, collection := range collectionParents {
		r.childCollectionIds[collection.ParentId] = append(r.childCollectionIds[collection.ParentId], collection.Id)
	}

	type latestCheckpointRow struct {
		AssetId      string `db:"asset_id"`
		CheckpointId string `db:"checkpoint_id"`
	}
	latestCheckpoints := []latestCheckpointRow{}
	if err := r.tx.SelectContext(r.ctx, &latestCheckpoints, `
		SELECT asset_id, id AS checkpoint_id
		FROM (
			SELECT asset_id, id,
				ROW_NUMBER() OVER (PARTITION BY asset_id ORDER BY created_at DESC) AS position
			FROM asset_checkpoint
			WHERE trashed = 0
		)
		WHERE position = 1
	`); err != nil {
		return err
	}
	for _, checkpoint := range latestCheckpoints {
		r.latestCheckpointIdsByAsset[checkpoint.AssetId] = checkpoint.CheckpointId
	}
	type checkpointIdentityRow struct {
		Id      string `db:"id"`
		AssetId string `db:"asset_id"`
		Trashed bool   `db:"trashed"`
	}
	checkpointIdentities := []checkpointIdentityRow{}
	if err := r.tx.SelectContext(r.ctx, &checkpointIdentities, `
		SELECT id, asset_id, trashed FROM asset_checkpoint
	`); err != nil {
		return err
	}
	for _, checkpoint := range checkpointIdentities {
		r.checkpointsById[checkpoint.Id] = dependencyCheckpoint{
			assetId: checkpoint.AssetId,
			trashed: checkpoint.Trashed,
		}
	}
	return nil
}

func (r *dependencyBuildResolver) checkCancelled() error {
	if err := r.ctx.Err(); err != nil {
		return err
	}
	return nil
}

func (r *dependencyBuildResolver) report(message string, current, total int) {
	if r.progress != nil {
		r.progress(message, current, total)
	}
}

func dependencyResolutionLabel(edge models.AssetDependencyEdge) string {
	if edge.ResolutionMode == DependencyResolutionTagged {
		return edge.TagName
	}
	if edge.ResolutionMode == DependencyResolutionPinned {
		return edge.ResolvedCheckpointLabel
	}
	return ""
}

func hydrateDependencyBuildEntries(
	ctx context.Context,
	tx *sqlx.Tx,
	entries []models.DependencyBuildPlanEntry,
) error {
	if len(entries) == 0 {
		return nil
	}
	assetIds := make([]string, 0, len(entries))
	checkpointIds := make([]string, 0, len(entries))
	for _, entry := range entries {
		assetIds = append(assetIds, entry.AssetId)
		checkpointIds = append(checkpointIds, entry.CheckpointId)
	}
	jsonAssetIds, err := json.Marshal(assetIds)
	if err != nil {
		return err
	}
	jsonCheckpointIds, err := json.Marshal(checkpointIds)
	if err != nil {
		return err
	}

	type assetDisplay struct {
		Id        string `db:"id"`
		Name      string `db:"name"`
		Extension string `db:"extension"`
	}
	assets := []assetDisplay{}
	if err = tx.SelectContext(ctx, &assets, `
		SELECT id, name, extension FROM asset
		WHERE id IN (SELECT value FROM json_each(?)) AND trashed = 0
	`, jsonAssetIds); err != nil {
		return err
	}
	assetsById := make(map[string]assetDisplay, len(assets))
	for _, asset := range assets {
		assetsById[asset.Id] = asset
	}

	type checkpointChunks struct {
		Id     string `db:"id"`
		Chunks string `db:"chunks"`
	}
	checkpoints := []checkpointChunks{}
	if err = tx.SelectContext(ctx, &checkpoints, `
		SELECT id, chunks FROM asset_checkpoint
		WHERE id IN (SELECT value FROM json_each(?)) AND trashed = 0
	`, jsonCheckpointIds); err != nil {
		return err
	}
	chunksByCheckpoint := make(map[string]string, len(checkpoints))
	for _, checkpoint := range checkpoints {
		chunksByCheckpoint[checkpoint.Id] = checkpoint.Chunks
	}
	availableChunkHashes := []string{}
	if err = tx.SelectContext(ctx, &availableChunkHashes, "SELECT hash FROM chunk"); err != nil {
		return err
	}
	availableChunks := make(map[string]bool, len(availableChunkHashes))
	for _, hash := range availableChunkHashes {
		availableChunks[hash] = true
	}
	fileStatuses, err := GetFilesStatusContext(ctx, tx, assetIds)
	if err != nil {
		return err
	}

	for i := range entries {
		if err = ctx.Err(); err != nil {
			return err
		}
		entry := &entries[i]
		asset, found := assetsById[entry.AssetId]
		if !found {
			return fmt.Errorf("asset %s not found while preparing dependency plan", entry.AssetId)
		}
		chunks, found := chunksByCheckpoint[entry.CheckpointId]
		if !found {
			return fmt.Errorf("checkpoint %s not found while preparing dependency plan", entry.CheckpointId)
		}
		entry.AssetName = asset.Name
		entry.AssetExtension = asset.Extension
		entry.MissingChunks = checkpointHasMissingChunks(chunks, availableChunks)
		entry.FileStatus = fileStatuses[entry.AssetId]
		entry.RequiresOverwrite = entry.FileStatus == "modified"
	}
	return nil
}

func checkpointHasMissingChunks(chunks string, available map[string]bool) bool {
	if chunks == "" {
		return true
	}
	for _, hash := range strings.Split(chunks, ",") {
		if hash != "" && !available[hash] {
			return true
		}
	}
	return false
}

func appendPath(path []string, assetId string) []string {
	result := append([]string{}, path...)
	return append(result, assetId)
}

func buildPlanFingerprint(plan models.DependencyBuildPlan) string {
	parts := []string{plan.RootAssetId}
	for _, entry := range plan.Entries {
		parts = append(parts, strings.Join([]string{
			entry.AssetId,
			entry.CheckpointId,
			fmt.Sprintf("%d", entry.DependencyDepth),
			entry.ResolutionMode,
			entry.DependencyEdgeId,
			entry.DependencyCollectionId,
			entry.RequestedByAssetId,
			strings.Join(entry.ResolutionPath, ">"),
		}, "|"))
	}
	for _, conflict := range plan.Conflicts {
		parts = append(parts, conflict.AssetId+"|"+strings.Join(conflict.CheckpointIds, ",")+"|"+conflict.Message)
	}
	digest := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(digest[:])
}

func resolveReachableDependencyAssets(tx *sqlx.Tx, rootAssetId string) ([]string, error) {
	visitedAssets := map[string]bool{}
	visitedCollections := map[string]bool{}
	result := []string{}
	assetQueue := []string{rootAssetId}
	visitedAssets[rootAssetId] = true

	for len(assetQueue) > 0 {
		assetId := assetQueue[0]
		assetQueue = assetQueue[1:]
		result = append(result, assetId)

		dependencyAssetIds := []string{}
		if err := tx.Select(&dependencyAssetIds, `
			SELECT ad.dependency_id
			FROM asset_dependency ad
			JOIN asset a ON a.id = ad.dependency_id
			WHERE ad.asset_id = ? AND a.trashed = 0
			ORDER BY ad.id
		`, assetId); err != nil {
			return nil, err
		}
		for _, dependencyAssetId := range dependencyAssetIds {
			if !visitedAssets[dependencyAssetId] {
				visitedAssets[dependencyAssetId] = true
				assetQueue = append(assetQueue, dependencyAssetId)
			}
		}

		collectionIds := []string{}
		if err := tx.Select(&collectionIds, `
			SELECT cd.dependency_id
			FROM collection_dependency cd
			JOIN collection c ON c.id = cd.dependency_id
			WHERE cd.asset_id = ? AND c.trashed = 0
			ORDER BY cd.id
		`, assetId); err != nil {
			return nil, err
		}
		for len(collectionIds) > 0 {
			collectionId := collectionIds[0]
			collectionIds = collectionIds[1:]
			if visitedCollections[collectionId] {
				continue
			}
			visitedCollections[collectionId] = true

			collectionAssetIds := []string{}
			if err := tx.Select(&collectionAssetIds, `
				SELECT id FROM asset
				WHERE collection_id = ? AND trashed = 0
				ORDER BY id
			`, collectionId); err != nil {
				return nil, err
			}
			for _, dependencyAssetId := range collectionAssetIds {
				if !visitedAssets[dependencyAssetId] {
					visitedAssets[dependencyAssetId] = true
					assetQueue = append(assetQueue, dependencyAssetId)
				}
			}

			childCollectionIds := []string{}
			if err := tx.Select(&childCollectionIds, `
				SELECT id FROM collection
				WHERE parent_id = ? AND trashed = 0
				ORDER BY id
			`, collectionId); err != nil {
				return nil, err
			}
			collectionIds = append(collectionIds, childCollectionIds...)
		}
	}
	return result, nil
}

// ResolveBuildDependencies returns dependency-first asset IDs from an exact plan.
func ResolveBuildDependencies(tx *sqlx.Tx, rootAssetId string) ([]string, error) {
	plan, err := ResolveDependencyBuildPlan(tx, rootAssetId)
	if err != nil {
		return nil, err
	}
	assetIds := make([]string, 0, len(plan.Entries))
	for _, entry := range plan.Entries {
		assetIds = append(assetIds, entry.AssetId)
	}
	return assetIds, nil
}
