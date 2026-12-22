package services

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"clustta/internal/base_service"
	"clustta/internal/ignore"
	"clustta/internal/repository"
	"clustta/internal/repository/models"
	"clustta/internal/transfer"
	"clustta/internal/utils"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

const MaxCheckpointGroupFiles = 512

var ErrCheckpointGroupChanged = errors.New("selected files or checkpoints changed - refresh the selection and retry")

type CheckpointGroupEntry struct {
	Path         string `json:"path"`
	Action       string `json:"action"`
	FromPath     string `json:"from_path,omitempty"`
	AssetID      string `json:"asset_id,omitempty"`
	CheckpointID string `json:"checkpoint_id,omitempty"`
	Checksum     string `json:"checksum,omitempty"`
}

type CheckpointGroupRequest struct {
	Message string                 `json:"message"`
	Entries []CheckpointGroupEntry `json:"entries"`
}

type CheckpointGroupResult struct {
	GroupID     string                 `json:"group_id"`
	Entries     []CheckpointGroupEntry `json:"entries"`
	Checkpoints []models.Checkpoint    `json:"checkpoints"`
	Synced      bool                   `json:"synced"`
}

type groupFile struct {
	entry    CheckpointGroupEntry
	root     string
	filename string
	snapshot string
	info     os.FileInfo
}

// PreviewCheckpointGroup resolves the exact local content and checkpoint bases for review.
func PreviewCheckpointGroup(projectPath string, entries []CheckpointGroupEntry) ([]CheckpointGroupEntry, error) {
	db, err := utils.OpenDb(projectPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	files, err := resolveGroupFiles(tx, entries, false)
	if err != nil {
		return nil, err
	}
	result := make([]CheckpointGroupEntry, 0, len(files))
	for _, file := range files {
		result = append(result, file.entry)
	}
	return result, nil
}

// CreateCheckpointGroup commits reviewed paths and its retry receipt in one transaction.
func CreateCheckpointGroup(ctx context.Context, projectPath, requestKey string, request CheckpointGroupRequest, progress func(string, int)) (CheckpointGroupResult, error) {
	if requestKey == "" {
		return CheckpointGroupResult{}, errors.New("idempotency key is required")
	}
	release, err := transfer.Exclusive(projectPath)
	if err != nil {
		return CheckpointGroupResult{}, err
	}
	defer release()
	db, err := utils.OpenDb(projectPath)
	if err != nil {
		return CheckpointGroupResult{}, err
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return CheckpointGroupResult{}, err
	}
	defer tx.Rollback()
	user, role, err := activeAssetRole(tx)
	if err != nil {
		return CheckpointGroupResult{}, err
	}
	// This local receipt is committed with the changes, including deletion-only groups.
	if _, err = tx.Exec(`CREATE TABLE IF NOT EXISTS bridge_checkpoint_group_receipt (
		request_key TEXT PRIMARY KEY, author_id TEXT NOT NULL, fingerprint TEXT NOT NULL, result TEXT NOT NULL
	)`); err != nil {
		return CheckpointGroupResult{}, err
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return CheckpointGroupResult{}, err
	}
	digest := sha256.Sum256(encoded)
	fingerprint := hex.EncodeToString(digest[:])
	var receipt struct {
		Author      string `db:"author_id"`
		Fingerprint string `db:"fingerprint"`
		Result      string `db:"result"`
	}
	err = tx.Get(&receipt, "SELECT author_id, fingerprint, result FROM bridge_checkpoint_group_receipt WHERE request_key = ?", requestKey)
	if err == nil {
		if receipt.Author != user.Id || receipt.Fingerprint != fingerprint {
			return CheckpointGroupResult{}, errors.New("idempotency key was already used for a different request")
		}
		var result CheckpointGroupResult
		err = json.Unmarshal([]byte(receipt.Result), &result)
		return result, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return CheckpointGroupResult{}, err
	}
	files, err := resolveGroupFiles(tx, request.Entries, true)
	if err != nil {
		return CheckpointGroupResult{}, err
	}
	defer func() {
		for _, file := range files {
			if file.snapshot != "" {
				if err := os.Remove(file.snapshot); err != nil {
					log.Printf("checkpoint snapshot cleanup: %v", err)
				}
			}
		}
	}()
	for index := range files {
		if err = ctx.Err(); err != nil {
			return CheckpointGroupResult{}, err
		}
		if files[index].entry.Action != "delete" {
			files[index].snapshot, err = snapshotGroupFile(files[index])
			if err != nil {
				return CheckpointGroupResult{}, fmt.Errorf("%s: %w", files[index].entry.Path, err)
			}
		}
		if progress != nil {
			progress("Preparing "+files[index].entry.Path, (index+1)*40/len(files))
		}
	}
	result := CheckpointGroupResult{GroupID: uuid.NewString(), Entries: []CheckpointGroupEntry{}, Checkpoints: []models.Checkpoint{}}
	for index, file := range files {
		if err = ctx.Err(); err != nil {
			return CheckpointGroupResult{}, err
		}
		entry, checkpoint, applyErr := applyGroupFile(tx, file, user, role, request.Message, result.GroupID)
		if applyErr != nil {
			return CheckpointGroupResult{}, fmt.Errorf("%s: %w", file.entry.Path, applyErr)
		}
		result.Entries = append(result.Entries, entry)
		if checkpoint.Id != "" {
			result.Checkpoints = append(result.Checkpoints, checkpoint)
		}
		if progress != nil {
			progress("Checkpointing "+entry.Path, 40+(index+1)*50/len(files))
		}
	}
	for _, file := range files {
		if err = verifyGroupFile(file); err != nil {
			return CheckpointGroupResult{}, fmt.Errorf("%s: %w", file.entry.Path, err)
		}
	}
	if err = ctx.Err(); err != nil {
		return CheckpointGroupResult{}, err
	}
	encoded, err = json.Marshal(result)
	if err != nil {
		return CheckpointGroupResult{}, err
	}
	if _, err = tx.Exec("INSERT INTO bridge_checkpoint_group_receipt VALUES (?, ?, ?, ?)", requestKey, user.Id, fingerprint, string(encoded)); err != nil {
		return CheckpointGroupResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return CheckpointGroupResult{}, err
	}
	return result, nil
}

func resolveGroupFiles(tx *sqlx.Tx, entries []CheckpointGroupEntry, reviewed bool) ([]groupFile, error) {
	if len(entries) == 0 || len(entries) > MaxCheckpointGroupFiles {
		return nil, fmt.Errorf("select between 1 and %d files", MaxCheckpointGroupFiles)
	}
	root, err := utils.GetProjectWorkingDir(tx)
	if err != nil {
		return nil, err
	}
	patterns, err := repository.GetIgnoreList(tx)
	if err != nil {
		return nil, err
	}
	ignored := ignore.CompileIgnoreLines(patterns...)
	user, role, err := activeAssetRole(tx)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	files := make([]groupFile, 0, len(entries))
	for _, requested := range entries {
		filename, err := groupPath(root, requested.Path)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(filename)
		if seen[key] {
			return nil, fmt.Errorf("duplicate path: %s", requested.Path)
		}
		seen[key] = true
		if ignored.MatchesPath(requested.Path) {
			return nil, fmt.Errorf("ignored path: %s", requested.Path)
		}
		entry := requested
		entry.AssetID, entry.CheckpointID, entry.Checksum = "", "", ""
		if err := validateGroupCollectionCase(tx, entry.Path); err != nil {
			return nil, err
		}
		lookup := requested.Path
		if entry.Action == "rename" {
			if ignored.MatchesPath(entry.FromPath) {
				return nil, fmt.Errorf("ignored rename source: %s", entry.FromPath)
			}
			if _, err := groupPath(root, entry.FromPath); err != nil {
				return nil, err
			}
			if seen[strings.ToLower(filepath.Join(root, entry.FromPath))] {
				return nil, errors.New("overlapping rename paths")
			}
			seen[strings.ToLower(filepath.Join(root, entry.FromPath))] = true
			lookup = entry.FromPath
			if _, err := os.Stat(filepath.Join(root, lookup)); !errors.Is(err, os.ErrNotExist) {
				return nil, errors.New("rename source must already be absent; include redirectors as modified files instead")
			}
		}
		assetID, found, err := groupAssetID(tx, lookup)
		if err != nil {
			return nil, err
		}
		if entry.Action == "" {
			if found {
				entry.Action = "modify"
			} else {
				entry.Action = "add"
			}
		}
		switch entry.Action {
		case "add":
			if found {
				return nil, fmt.Errorf("%s is already tracked", entry.Path)
			}
			if err := authorizeTrackAssetRole(role, false); err != nil {
				return nil, err
			}
			if _, err := resolveTrackAssetCollection(tx, entry.Path, user, role); err != nil {
				return nil, err
			}
		case "modify", "delete", "rename":
			if !found {
				return nil, fmt.Errorf("%s is not tracked", lookup)
			}
			action := assetActionCreateCheckpoint
			if entry.Action == "delete" {
				action = assetActionDelete
			}
			if entry.Action == "rename" {
				action = assetActionUpdate
			}
			if err := authorizeAssetActionTx(tx, action, []string{assetID}); err != nil {
				return nil, err
			}
			checkpoint, err := repository.GetLatestCheckpoint(tx, assetID)
			if err != nil {
				return nil, err
			}
			entry.AssetID, entry.CheckpointID = assetID, checkpoint.Id
			if entry.Action == "rename" {
				if err := authorizeAssetActionTx(tx, assetActionCreateCheckpoint, []string{assetID}); err != nil {
					return nil, err
				}
				if _, err := resolveTrackAssetCollection(tx, entry.Path, user, role); err != nil {
					return nil, err
				}
				_, exists, err := groupAssetID(tx, entry.Path)
				if err != nil {
					return nil, err
				}
				if exists {
					return nil, errors.New("rename destination is already tracked")
				}
			}
		default:
			return nil, fmt.Errorf("unsupported action %q", entry.Action)
		}
		file := groupFile{entry: entry, root: root, filename: filename}
		file.info, err = os.Stat(filename)
		if entry.Action == "delete" {
			if !errors.Is(err, os.ErrNotExist) && (reviewed || err != nil) {
				return nil, fmt.Errorf("%s must already be deleted on disk", entry.Path)
			}
		} else {
			if err != nil {
				return nil, err
			}
			if !file.info.Mode().IsRegular() || file.info.Size() == 0 {
				return nil, fmt.Errorf("%s must be a non-empty regular file", entry.Path)
			}
			file.entry.Checksum, err = utils.GenerateXXHashChecksum(filename)
			if err != nil {
				return nil, err
			}
		}
		if reviewed && (requested.AssetID != file.entry.AssetID || requested.CheckpointID != file.entry.CheckpointID || requested.Checksum != file.entry.Checksum) {
			return nil, fmt.Errorf("%s: %w", entry.Path, ErrCheckpointGroupChanged)
		}
		files = append(files, file)
	}
	return files, nil
}

func groupPath(root, relative string) (string, error) {
	if relative == "" || filepath.IsAbs(relative) || strings.Contains(relative, "\\") || strings.Contains(relative, ":") {
		return "", errors.New("paths must use project-relative forward slashes")
	}
	for _, segment := range strings.Split(relative, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.TrimSpace(segment) != segment || strings.HasSuffix(segment, ".") {
			return "", errors.New("invalid project-relative path")
		}
		switch strings.ToLower(segment) {
		case ".git", ".svn", ".godot", "binaries", "intermediate", "saved", "deriveddatacache":
			return "", fmt.Errorf("generated or repository path is excluded: %s", relative)
		}
	}
	root = canonicalTrackPath(root)
	filename := filepath.Join(root, filepath.FromSlash(relative))
	// Resolve each existing parent even when the leaf has already been deleted.
	for current := filename; current != root; current = filepath.Dir(current) {
		resolved, err := filepath.EvalSymlinks(current)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		rel, err := filepath.Rel(root, resolved)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", errors.New("path escapes project working directory")
		}
		if !strings.EqualFold(filepath.Clean(current), filepath.Clean(resolved)) {
			return "", errors.New("symlink aliases are not supported in checkpoint groups")
		}
		break
	}
	return filename, nil
}

func snapshotGroupFile(file groupFile) (string, error) {
	source, err := os.Open(file.filename)
	if err != nil {
		return "", err
	}
	defer source.Close()
	snapshot, err := os.CreateTemp("", "clustta-group-*"+filepath.Ext(file.filename))
	if err != nil {
		return "", err
	}
	name := snapshot.Name()
	_, copyErr := io.Copy(snapshot, source)
	closeErr := snapshot.Close()
	if copyErr != nil {
		err = copyErr
	} else {
		err = closeErr
	}
	if err == nil {
		err = os.Chtimes(name, file.info.ModTime(), file.info.ModTime())
	}
	if err == nil {
		var checksum string
		checksum, err = utils.GenerateXXHashChecksum(name)
		if err == nil && checksum != file.entry.Checksum {
			err = ErrCheckpointGroupChanged
		}
	}
	if err != nil {
		if removeErr := os.Remove(name); removeErr != nil {
			log.Printf("snapshot cleanup: %v", removeErr)
		}
		return "", err
	}
	return name, nil
}

func verifyGroupFile(file groupFile) error {
	if _, err := groupPath(file.root, file.entry.Path); err != nil {
		return err
	}
	if file.entry.Action == "rename" {
		previous, err := groupPath(file.root, file.entry.FromPath)
		if err != nil {
			return err
		}
		if _, err = os.Stat(previous); !errors.Is(err, os.ErrNotExist) {
			return ErrCheckpointGroupChanged
		}
	}
	info, err := os.Stat(file.filename)
	if file.entry.Action == "delete" {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return ErrCheckpointGroupChanged
	}
	if err != nil || !os.SameFile(file.info, info) || info.Size() != file.info.Size() || !info.ModTime().Equal(file.info.ModTime()) {
		return ErrCheckpointGroupChanged
	}
	checksum, err := utils.GenerateXXHashChecksum(file.filename)
	if err != nil {
		return err
	}
	if checksum != file.entry.Checksum {
		return ErrCheckpointGroupChanged
	}
	return nil
}

func groupAssetID(tx *sqlx.Tx, relative string) (string, bool, error) {
	var rows []struct {
		ID   string `db:"id"`
		Path string `db:"path"`
	}
	err := tx.Select(&rows, "SELECT id, asset_path || extension AS path FROM full_asset WHERE lower(asset_path || extension) = lower(?) AND trashed = 0", "/"+relative)
	if err != nil {
		return "", false, err
	}
	if len(rows) == 0 {
		return "", false, nil
	}
	if len(rows) != 1 || rows[0].Path != "/"+relative {
		return "", false, fmt.Errorf("path case differs from tracked asset: %s", relative)
	}
	return rows[0].ID, true, nil
}

func validateGroupCollectionCase(tx *sqlx.Tx, relative string) error {
	for _, collectionPath := range utils.GetCollectionPaths(utils.GetParent(relative)) {
		var count int
		if err := tx.Get(&count, "SELECT COUNT(*) FROM full_collection WHERE lower(collection_path) = lower(?) AND collection_path != ?", collectionPath, collectionPath); err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("collection path case differs from tracked folder: %s", relative)
		}
	}
	return nil
}

func applyGroupFile(tx *sqlx.Tx, file groupFile, user models.User, role models.Role, message, groupID string) (CheckpointGroupEntry, models.Checkpoint, error) {
	entry := file.entry
	var checkpoint models.Checkpoint
	if entry.Action == "delete" {
		err := applyAssetActivity(tx, user.Id, "", []string{entry.AssetID}, func() error { return repository.DeleteAsset(tx, entry.AssetID, false, true) })
		return entry, checkpoint, err
	}
	if entry.Action == "add" || entry.Action == "rename" {
		collection, err := resolveTrackAssetCollection(tx, entry.Path, user, role)
		if err != nil {
			return entry, checkpoint, err
		}
		name := strings.TrimSuffix(filepath.Base(entry.Path), filepath.Ext(entry.Path))
		if entry.Action == "add" {
			assetType, err := repository.GetAssetTypeByName(tx, "generic")
			if err != nil {
				return entry, checkpoint, err
			}
			status, err := repository.GetStatusByShortName(tx, "todo")
			if err != nil {
				return entry, checkpoint, err
			}
			entry.AssetID = uuid.NewString()
			if message == "" {
				message = initialCheckpointComment
			}
			err = repository.CreateAssetFast(tx, entry.AssetID, name, assetType.Id, collection, true, "", file.snapshot, "", user.Id, message, groupID, entry.Path, status.Id, func(int, int, string, string) {})
			if err != nil {
				return entry, checkpoint, err
			}
			checkpoint, err = repository.GetLatestCheckpoint(tx, entry.AssetID)
			return entry, checkpoint, err
		}
		if err := applyAssetActivity(tx, user.Id, "", []string{entry.AssetID}, func() error {
			return base_service.Update(tx, "asset", entry.AssetID, map[string]interface{}{"name": name, "collection_id": collection, "extension": filepath.Ext(entry.Path)})
		}); err != nil {
			return entry, checkpoint, err
		}
		if err := base_service.UpdateMtime(tx, "asset", entry.AssetID, utils.GetEpochTime()); err != nil {
			return entry, checkpoint, err
		}
	}
	latest, err := repository.GetLatestCheckpoint(tx, entry.AssetID)
	if err != nil {
		return entry, checkpoint, err
	}
	if latest.XXHashChecksum == entry.Checksum {
		return entry, checkpoint, nil
	}
	checkpoint, err = repository.CreateCheckpoint(tx, entry.AssetID, message, "", "", 0, 0, file.snapshot, user.Id, "", groupID, func(int, int, string, string) {})
	return entry, checkpoint, err
}
