package mcpserver

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"clustta/internal/auth_service"
	"clustta/internal/constants"
	"clustta/internal/manifest"
	"clustta/internal/repository/sync_service"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func manifestRemoteURL(m manifest.Manifest) string {
	base := strings.TrimRight(strings.TrimSpace(m.StudioURL), "/")
	if base == "" {
		base = strings.TrimRight(constants.HOST, "/") + "/studio/" + url.PathEscape(m.Studio)
	}
	return base + "/" + url.PathEscape(m.Project)
}

func runManifestTool(
	ctx context.Context,
	req *mcp.CallToolRequest,
	repoDir string,
	isUpdate bool,
	assetIDs []string,
	dryRun, allowModified bool,
	cacheDir string,
) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(repoDir) == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		repoDir = cwd
	}
	repoRoot, manifestPath, found, err := manifest.FindManifest(repoDir)
	if err != nil {
		return toolErrorResult(err), nil, nil
	}
	if !found {
		return toolErrorResult(fmt.Errorf("%s not found starting from %s", manifest.ManifestFilename, repoDir)), nil, nil
	}
	m, err := manifest.LoadManifest(manifestPath)
	if err != nil {
		return toolErrorResult(err), nil, nil
	}
	dbPath := manifest.ResolveDBPath(repoRoot, m, cacheDir)
	remote := manifestRemoteURL(m)
	userID := ""
	if user, uErr := auth_service.GetActiveUser(); uErr == nil {
		userID = user.Id
	}

	if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
		if dryRun {
			return toolErrorResult(fmt.Errorf("local project DB %s not found; run without dry_run to clone", dbPath)), nil, nil
		}
		if userID == "" {
			return toolErrorResult(fmt.Errorf("authentication required to clone project (run 'clst auth login' or set CLUSTTA_TOKEN)")), nil, nil
		}
		if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
			return toolErrorResult(err), nil, nil
		}
		if err := sync_service.CloneProjectMetadataOnly(ctx, remote, dbPath, m.Studio, repoRoot, auth_service.User{Id: userID}, sync_service.SyncOptions{
			OnlyLatestCheckpoints: false,
			AssetDependencies:     true,
		}, nil); err != nil {
			return toolErrorResult(err), nil, nil
		}
	}

	lockPath := filepath.Join(repoRoot, manifest.LockfileFilename)
	var existingLock *manifest.Lockfile
	if loaded, lErr := manifest.LoadLockfile(lockPath); lErr == nil {
		existingLock = &loaded
	}
	useLock := !isUpdate && existingLock != nil
	plan, err := manifest.BuildSyncPlan(repoRoot, dbPath, m, existingLock, useLock, assetIDs)
	if err != nil {
		return toolErrorResult(err), nil, nil
	}
	if dryRun {
		return jsonResult(plan)
	}
	newLock, err := manifest.Materialize(ctx, repoRoot, plan, remote, userID, allowModified, progressCallback(ctx, req))
	if err != nil {
		return toolErrorResult(err), nil, nil
	}
	if err := manifest.SaveLockfile(lockPath, newLock); err != nil {
		return toolErrorResult(err), nil, nil
	}
	return jsonResult(newLock)
}

func registerManifestTools(srv *mcp.Server) {
	type checkArgs struct {
		RepoDir string `json:"repo_dir,omitempty" jsonschema:"Directory inside a repo containing clustta.manifest.json"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "check_manifest",
		Description: "Offline check comparing materialized files on disk against clustta.lock SHA-256 hashes.",
		Annotations: readOnlyAnnotations("Check Manifest"),
	}, func(_ context.Context, _ *mcp.CallToolRequest, args checkArgs) (*mcp.CallToolResult, any, error) {
		dir := args.RepoDir
		if strings.TrimSpace(dir) == "" {
			cwd, err := os.Getwd()
			if err != nil {
				return toolErrorResult(err), nil, nil
			}
			dir = cwd
		}
		repoRoot, _, found, err := manifest.FindManifest(dir)
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		if !found {
			return toolErrorResult(fmt.Errorf("%s not found starting from %s", manifest.ManifestFilename, dir)), nil, nil
		}
		lock, err := manifest.LoadLockfile(filepath.Join(repoRoot, manifest.LockfileFilename))
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		report, err := manifest.CheckLockfile(repoRoot, lock)
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(report)
	})

	type syncArgs struct {
		RepoDir       string `json:"repo_dir,omitempty" jsonschema:"Directory inside a repo containing clustta.manifest.json"`
		DryRun        bool   `json:"dry_run,omitempty" jsonschema:"Return the materialization plan without modifying files"`
		AllowModified bool   `json:"allow_modified,omitempty" jsonschema:"Allow overwriting locally modified files"`
		CacheDir      string `json:"cache_dir,omitempty" jsonschema:"Optional shared directory for .clst databases"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "sync_manifest",
		Description: "Reproducibly materialize art assets and dependencies from clustta.lock (or resolve clustta.manifest.json when no lockfile exists).",
		Annotations: mutatingAnnotations("Sync Manifest", false),
	}, func(ctx context.Context, req *mcp.CallToolRequest, args syncArgs) (*mcp.CallToolResult, any, error) {
		return runManifestTool(ctx, req, args.RepoDir, false, nil, args.DryRun, args.AllowModified, args.CacheDir)
	})

	type updateArgs struct {
		RepoDir       string   `json:"repo_dir,omitempty" jsonschema:"Directory inside a repo containing clustta.manifest.json"`
		AssetIDs      []string `json:"asset_ids,omitempty" jsonschema:"Optional subset of manifest asset IDs to re-resolve"`
		DryRun        bool     `json:"dry_run,omitempty" jsonschema:"Return the update plan without modifying files"`
		AllowModified bool     `json:"allow_modified,omitempty" jsonschema:"Allow overwriting locally modified files"`
		CacheDir      string   `json:"cache_dir,omitempty" jsonschema:"Optional shared directory for .clst databases"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "update_manifest",
		Description: "Re-resolve moving tags in clustta.manifest.json, materialize updated assets and dependencies, and rewrite clustta.lock.",
		Annotations: mutatingAnnotations("Update Manifest", false),
	}, func(ctx context.Context, req *mcp.CallToolRequest, args updateArgs) (*mcp.CallToolResult, any, error) {
		return runManifestTool(ctx, req, args.RepoDir, true, args.AssetIDs, args.DryRun, args.AllowModified, args.CacheDir)
	})
}
