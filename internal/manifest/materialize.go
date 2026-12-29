package manifest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"clustta/internal/repository"
	"clustta/internal/repository/models"
	"clustta/internal/repository/sync_service"
	"clustta/internal/utils"
	"github.com/jmoiron/sqlx"
)

const (
	ActionFetch     = "fetch"
	ActionUpdate    = "update"
	ActionUnchanged = "unchanged"
	ActionConflict  = "conflict"
)

type PlanItem struct {
	AssetID              string `json:"asset_id"`
	AssetPath            string `json:"asset_path"`
	TargetPath           string `json:"target_path"`
	CheckpointID         string `json:"checkpoint_id"`
	PreviousCheckpointID string `json:"previous_checkpoint_id,omitempty"`
	ResolvedFromTag      string `json:"resolved_from_tag,omitempty"`
	ResolvedFrom         string `json:"resolved_from,omitempty"`
	Action               string `json:"action"`
	IsDependency         bool   `json:"is_dependency"`
	LocalModified        bool   `json:"local_modified"`
	ExpectedSize         int64  `json:"expected_size,omitempty"`
	ExpectedSHA256       string `json:"expected_sha256,omitempty"`
}

type SyncPlan struct {
	Studio    string     `json:"studio"`
	Project   string     `json:"project"`
	DBPath    string     `json:"db_path"`
	OutputDir string     `json:"output_dir"`
	Mode      string     `json:"mode"`
	Items     []PlanItem `json:"items"`
	Conflicts []string   `json:"conflicts,omitempty"`
}

func fullAssetRelPath(asset models.Asset) string {
	p := strings.TrimLeft(filepath.ToSlash(asset.AssetPath), "/")
	if asset.Extension != "" && !strings.HasSuffix(strings.ToLower(p), strings.ToLower(asset.Extension)) {
		p += asset.Extension
	}
	return p
}

func resolveCheckpointForTag(tx *sqlx.Tx, assetID, tagName string) (models.Checkpoint, error) {
	tags, err := repository.GetCheckpointTagsForAsset(tx, assetID)
	if err != nil {
		return models.Checkpoint{}, err
	}
	for _, t := range tags {
		if strings.EqualFold(t.Name, tagName) {
			return repository.GetCheckpoint(tx, t.CheckpointId)
		}
	}
	return models.Checkpoint{}, fmt.Errorf("tag %q not found on asset %s", tagName, assetID)
}

// ResolveFromDB resolves manifest assets (and transitive dependencies) from a local .clst DB.
func ResolveFromDB(dbPath string, m Manifest, filterAssetIDs []string) ([]LockEntry, error) {
	dbConn, err := utils.OpenDb(dbPath)
	if err != nil {
		return nil, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	filter := map[string]bool{}
	for _, id := range filterAssetIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			filter[trimmed] = true
		}
	}

	rootIDs := make([]string, 0, len(m.Assets))
	for id := range m.Assets {
		if len(filter) == 0 || filter[id] {
			rootIDs = append(rootIDs, id)
		}
	}
	sort.Strings(rootIDs)

	resolved := map[string]LockEntry{}
	var visit func(assetID string, cp models.Checkpoint, fromTag, fromRef string, isDep bool) error
	visit = func(assetID string, cp models.Checkpoint, fromTag, fromRef string, isDep bool) error {
		if _, seen := resolved[assetID]; seen {
			return nil
		}
		asset, err := repository.GetAsset(tx, assetID)
		if err != nil {
			return fmt.Errorf("load asset %s: %w", assetID, err)
		}
		resolved[assetID] = LockEntry{
			AssetID:         assetID,
			AssetPath:       fullAssetRelPath(asset),
			CheckpointID:    cp.Id,
			ResolvedFromTag: fromTag,
			ResolvedFrom:    fromRef,
			Size:            int64(cp.FileSize),
			IsDependency:    isDep,
		}
		edges, err := repository.GetAssetDependencyEdges(tx, assetID)
		if err != nil {
			return nil
		}
		for _, edge := range edges {
			depID := edge.DependencyId
			var depCP models.Checkpoint
			depTag := ""
			switch edge.ResolutionMode {
			case repository.DependencyResolutionPinned:
				if edge.CheckpointId != nil && *edge.CheckpointId != "" {
					depCP, err = repository.GetCheckpoint(tx, *edge.CheckpointId)
				} else {
					depCP, err = repository.GetLatestCheckpoint(tx, depID)
				}
			case repository.DependencyResolutionTagged:
				depTag = edge.TagName
				if edge.ResolvedCheckpointId != nil && *edge.ResolvedCheckpointId != "" {
					depCP, err = repository.GetCheckpoint(tx, *edge.ResolvedCheckpointId)
				} else if depTag != "" {
					depCP, err = resolveCheckpointForTag(tx, depID, depTag)
				} else {
					depCP, err = repository.GetLatestCheckpoint(tx, depID)
				}
			default:
				depCP, err = repository.GetLatestCheckpoint(tx, depID)
			}
			if err != nil {
				return fmt.Errorf("resolve dependency %s of %s: %w", depID, assetID, err)
			}
			if err := visit(depID, depCP, depTag, "dependency:"+assetID, true); err != nil {
				return err
			}
		}
		return nil
	}

	for _, id := range rootIDs {
		spec := m.Assets[id]
		var cp models.Checkpoint
		var err error
		if spec.Checkpoint != "" {
			cp, err = repository.GetCheckpoint(tx, spec.Checkpoint)
		} else {
			cp, err = resolveCheckpointForTag(tx, id, spec.Tag)
		}
		if err != nil {
			return nil, fmt.Errorf("resolve asset %s: %w", id, err)
		}
		if err := visit(id, cp, spec.Tag, "", false); err != nil {
			return nil, err
		}
	}

	entries := make([]LockEntry, 0, len(resolved))
	for _, entry := range resolved {
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].AssetPath < entries[j].AssetPath
	})
	return entries, nil
}

// ResolveAllFromDB resolves every non-trashed asset in a .clst DB to its latest checkpoint.
func ResolveAllFromDB(dbPath string) ([]LockEntry, error) {
	dbConn, err := utils.OpenDb(dbPath)
	if err != nil {
		return nil, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	ids := []string{}
	if err := tx.Select(&ids, `SELECT id FROM asset WHERE trashed = 0 ORDER BY id`); err != nil {
		return nil, err
	}
	entries := make([]LockEntry, 0, len(ids))
	for _, id := range ids {
		cp, cpErr := repository.GetLatestCheckpoint(tx, id)
		if cpErr != nil {
			continue
		}
		asset, aErr := repository.GetAsset(tx, id)
		if aErr != nil {
			continue
		}
		entries = append(entries, LockEntry{
			AssetID:      id,
			AssetPath:    fullAssetRelPath(asset),
			CheckpointID: cp.Id,
			Size:         int64(cp.FileSize),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].AssetPath < entries[j].AssetPath
	})
	return entries, nil
}

// BuildPullAllPlan builds a mirrored materialization plan for all tracked assets in dbPath.
func BuildPullAllPlan(repoRoot, dbPath, studio, project, outputDir string) (SyncPlan, error) {
	entries, err := ResolveAllFromDB(dbPath)
	if err != nil {
		return SyncPlan{}, err
	}
	if strings.TrimSpace(outputDir) == "" {
		outputDir = "."
	}
	outputRoot, err := OutputRoot(repoRoot, outputDir)
	if err != nil {
		return SyncPlan{}, err
	}
	plan := SyncPlan{
		Studio:    studio,
		Project:   project,
		DBPath:    dbPath,
		OutputDir: outputDir,
		Mode:      "all",
		Items:     make([]PlanItem, 0, len(entries)),
	}
	for _, entry := range entries {
		target, err := SafeTargetPath(outputRoot, entry.AssetPath)
		if err != nil {
			return SyncPlan{}, err
		}
		item := PlanItem{
			AssetID:      entry.AssetID,
			AssetPath:    entry.AssetPath,
			TargetPath:   target,
			CheckpointID: entry.CheckpointID,
			ExpectedSize: entry.Size,
			Action:       ActionFetch,
		}
		if info, statErr := os.Stat(target); statErr == nil && !info.IsDir() {
			if info.Size() == entry.Size {
				item.Action = ActionUnchanged
			} else {
				item.LocalModified = true
				item.Action = ActionConflict
				plan.Conflicts = append(plan.Conflicts, entry.AssetPath)
			}
		} else if statErr != nil && !os.IsNotExist(statErr) {
			return SyncPlan{}, statErr
		}
		plan.Items = append(plan.Items, item)
	}
	return plan, nil
}

// BuildSyncPlan constructs a mirrored materialization plan using either an existing lockfile or fresh manifest resolution.
func BuildSyncPlan(
	repoRoot, dbPath string,
	m Manifest,
	existingLock *Lockfile,
	useLockfile bool,
	filterAssetIDs []string,
) (SyncPlan, error) {
	outputDir := m.NormalizedOutputDir()
	outputRoot, err := OutputRoot(repoRoot, outputDir)
	if err != nil {
		return SyncPlan{}, err
	}

	prevByAsset := map[string]LockEntry{}
	if existingLock != nil {
		for _, e := range existingLock.Entries {
			prevByAsset[e.AssetID] = e
		}
	}

	var entries []LockEntry
	mode := "manifest"
	if useLockfile && existingLock != nil {
		mode = "lockfile"
		entries = existingLock.Entries
		if existingLock.OutputDir != "" {
			outputDir = existingLock.OutputDir
			outputRoot, err = OutputRoot(repoRoot, outputDir)
			if err != nil {
				return SyncPlan{}, err
			}
		}
	} else {
		entries, err = ResolveFromDB(dbPath, m, filterAssetIDs)
		if err != nil {
			return SyncPlan{}, err
		}
	}

	plan := SyncPlan{
		Studio:    m.Studio,
		Project:   m.Project,
		DBPath:    dbPath,
		OutputDir: outputDir,
		Mode:      mode,
		Items:     make([]PlanItem, 0, len(entries)),
	}

	for _, entry := range entries {
		target, err := SafeTargetPath(outputRoot, entry.AssetPath)
		if err != nil {
			return SyncPlan{}, err
		}
		prev, hadPrev := prevByAsset[entry.AssetID]
		item := PlanItem{
			AssetID:              entry.AssetID,
			AssetPath:            entry.AssetPath,
			TargetPath:           target,
			CheckpointID:         entry.CheckpointID,
			PreviousCheckpointID: prev.CheckpointID,
			ResolvedFromTag:      entry.ResolvedFromTag,
			ResolvedFrom:         entry.ResolvedFrom,
			IsDependency:         entry.IsDependency,
			ExpectedSize:         entry.Size,
			ExpectedSHA256:       entry.SHA256,
			Action:               ActionFetch,
		}

		if info, statErr := os.Stat(target); statErr == nil && !info.IsDir() {
			diskHash, _, hashErr := fileSHA256(target)
			if hashErr != nil {
				return SyncPlan{}, hashErr
			}
			switch {
			case entry.SHA256 != "" && strings.EqualFold(diskHash, entry.SHA256):
				item.Action = ActionUnchanged
			case hadPrev && prev.SHA256 != "" && !strings.EqualFold(diskHash, prev.SHA256):
				item.LocalModified = true
				item.Action = ActionConflict
				plan.Conflicts = append(plan.Conflicts, entry.AssetPath)
			case hadPrev && prev.CheckpointID == entry.CheckpointID:
				item.Action = ActionUnchanged
			case hadPrev:
				item.Action = ActionUpdate
			default:
				item.Action = ActionUpdate
			}
		} else if !os.IsNotExist(statErr) && statErr != nil {
			return SyncPlan{}, statErr
		}
		plan.Items = append(plan.Items, item)
	}
	return plan, nil
}

// Materialize downloads any missing chunks into plan.DBPath, restores files atomically
// to their mirrored paths under output_dir, and returns the updated lockfile.
func Materialize(
	ctx context.Context,
	repoRoot string,
	plan SyncPlan,
	remoteURL, userID string,
	allowModified bool,
	onProgress func(string, int),
) (Lockfile, error) {
	if len(plan.Conflicts) > 0 && !allowModified {
		return Lockfile{}, fmt.Errorf("refusing to overwrite locally modified file(s): %s (pass --allow-modified to override)", strings.Join(plan.Conflicts, ", "))
	}

	dbConn, err := utils.OpenDb(plan.DBPath)
	if err != nil {
		return Lockfile{}, err
	}
	defer dbConn.Close()

	// Find checkpoints with missing chunks.
	missingCPs := []string{}
	txRead, err := dbConn.Beginx()
	if err != nil {
		return Lockfile{}, err
	}
	for _, item := range plan.Items {
		if item.Action == ActionUnchanged {
			continue
		}
		cp, err := repository.GetCheckpoint(txRead, item.CheckpointID)
		if err != nil {
			txRead.Rollback()
			return Lockfile{}, fmt.Errorf("load checkpoint %s for %s: %w", item.CheckpointID, item.AssetPath, err)
		}
		if strings.TrimSpace(cp.Chunks) == "" {
			continue
		}
		missing, err := repository.CheckMissingChunks(txRead, strings.Split(cp.Chunks, ","))
		if err != nil {
			txRead.Rollback()
			return Lockfile{}, err
		}
		if len(missing) > 0 {
			missingCPs = append(missingCPs, cp.Id)
		}
	}
	_ = txRead.Rollback()

	if len(missingCPs) > 0 {
		if remoteURL == "" {
			return Lockfile{}, fmt.Errorf("%d checkpoint(s) are missing chunks locally and no remote URL is configured", len(missingCPs))
		}
		if onProgress != nil {
			onProgress("Downloading missing chunks", 10)
		}
		if err := sync_service.DownloadCheckpoints(ctx, plan.DBPath, remoteURL, missingCPs, userID, func(current, total int, message, extra string) {
			if onProgress == nil {
				return
			}
			pct := 10
			if total > 0 {
				pct = 10 + (30*current)/total
			}
			label := message
			if label == "" {
				label = "Downloading chunks"
			}
			if extra != "" {
				label = label + " | " + extra
			}
			onProgress(label, pct)
		}); err != nil {
			return Lockfile{}, err
		}
	}

	tx, err := dbConn.Beginx()
	if err != nil {
		return Lockfile{}, err
	}
	defer tx.Rollback()

	entries := make([]LockEntry, 0, len(plan.Items))
	total := len(plan.Items)
	for i, item := range plan.Items {
		if onProgress != nil && total > 0 {
			onProgress("Materializing "+item.AssetPath, 40+(60*i/total))
		}
		if item.Action != ActionUnchanged {
			cp, err := repository.GetCheckpoint(tx, item.CheckpointID)
			if err != nil {
				return Lockfile{}, err
			}
			if err := os.MkdirAll(filepath.Dir(item.TargetPath), 0755); err != nil {
				return Lockfile{}, err
			}
			if err := repository.RestoreFileFromChunks(tx, cp.Chunks, item.TargetPath, int64(cp.TimeModified), func(int, int, string, string) {}); err != nil {
				return Lockfile{}, fmt.Errorf("restore %s: %w", item.AssetPath, err)
			}
		}
		hash, size, err := fileSHA256(item.TargetPath)
		if err != nil {
			return Lockfile{}, fmt.Errorf("hash %s: %w", item.AssetPath, err)
		}
		entries = append(entries, LockEntry{
			AssetID:         item.AssetID,
			AssetPath:       item.AssetPath,
			CheckpointID:    item.CheckpointID,
			ResolvedFromTag: item.ResolvedFromTag,
			ResolvedFrom:    item.ResolvedFrom,
			Size:            size,
			SHA256:          hash,
			IsDependency:    item.IsDependency,
		})
	}
	if err := tx.Commit(); err != nil {
		return Lockfile{}, err
	}
	if onProgress != nil {
		onProgress("Done", 100)
	}
	return Lockfile{
		Version:   SchemaVersion,
		Studio:    plan.Studio,
		Project:   plan.Project,
		OutputDir: plan.OutputDir,
		Entries:   entries,
	}, nil
}
