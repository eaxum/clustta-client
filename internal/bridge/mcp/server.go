package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"clustta/internal/bridge"
	"clustta/internal/bridgeclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	serverName    = "clustta"
	serverVersion = "1.0.0"
)

func boolPtr(v bool) *bool { return &v }

func readOnlyAnnotations(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		Title:        title,
		ReadOnlyHint: true,
	}
}

func mutatingAnnotations(title string, destructive bool) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		Title:           title,
		ReadOnlyHint:    false,
		DestructiveHint: boolPtr(destructive),
	}
}

func toolErrorResult(err error) *mcp.CallToolResult {
	payload := map[string]any{"error": err.Error()}
	var apiErr *bridgeclient.APIError
	if errors.As(err, &apiErr) {
		payload["status_code"] = apiErr.StatusCode
		payload["error"] = apiErr.Message
		if apiErr.ErrorCode != "" {
			payload["error_code"] = apiErr.ErrorCode
		}
		payload["retryable"] = apiErr.Retryable
	}
	encoded, _ := json.Marshal(payload)
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: string(encoded)}},
	}
}

func jsonResult(value any) (*mcp.CallToolResult, any, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return toolErrorResult(err), nil, nil
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(encoded)}},
	}, nil, nil
}

func progressCallback(ctx context.Context, req *mcp.CallToolRequest) func(string, int) {
	if req == nil || req.Session == nil || req.Params == nil {
		return nil
	}
	token := req.Params.GetProgressToken()
	if token == nil {
		return nil
	}
	return func(stage string, progress int) {
		_ = req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
			ProgressToken: token,
			Message:       stage,
			Progress:      float64(progress),
			Total:         100,
		})
	}
}

func clientWithStudio(base *bridgeclient.Client, studio string) *bridgeclient.Client {
	copyClient := *base
	if strings.TrimSpace(studio) != "" {
		copyClient.Studio = strings.TrimSpace(studio)
	}
	return &copyClient
}

// NewServer constructs a curated Clustta MCP server backed by Bridge HTTP.
func NewServer(baseClient *bridgeclient.Client) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    serverName,
		Version: serverVersion,
	}, nil)

	registerReadTools(srv, baseClient)
	registerMutationTools(srv, baseClient)
	registerBatchTools(srv, baseClient)
	registerManifestTools(srv)
	registerResources(srv, baseClient)
	return srv
}

// NewHTTPHandler returns a Streamable HTTP handler ready to mount at /mcp.
func NewHTTPHandler(clientFactory func(*http.Request) *bridgeclient.Client) http.Handler {
	return mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return NewServer(clientFactory(r))
	}, nil)
}

// MountDefault mounts the curated MCP server on Bridge's /mcp route.
func MountDefault() {
	bridge.SetMCPHandler(NewHTTPHandler(func(r *http.Request) *bridgeclient.Client {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		return bridgeclient.New(bridgeclient.Config{
			BaseURL:   "http://" + bridge.DefaultAddress,
			Token:     strings.TrimSpace(token),
			Studio:    r.Header.Get("X-Clustta-Studio"),
			AutoStart: false,
		})
	}))
}

func registerReadTools(srv *mcp.Server, base *bridgeclient.Client) {
	type resolveContextArgs struct {
		FilePath string `json:"file_path" jsonschema:"Absolute path to a file or directory inside a Clustta workspace"`
		Studio   string `json:"studio,omitempty" jsonschema:"Optional studio name override"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "resolve_context",
		Description: "Resolve a local path to its Clustta studio, project, and optional tracked asset.",
		Annotations: readOnlyAnnotations("Resolve Context"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args resolveContextArgs) (*mcp.CallToolResult, any, error) {
		out, err := clientWithStudio(base, args.Studio).ResolveContext(ctx, args.FilePath)
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(out)
	})

	type emptyArgs struct{}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_studios",
		Description: "List locally configured Clustta studios.",
		Annotations: readOnlyAnnotations("List Studios"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyArgs) (*mcp.CallToolResult, any, error) {
		out, err := base.ListStudios(ctx)
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(out)
	})

	type studioArgs struct {
		Studio string `json:"studio,omitempty" jsonschema:"Optional studio name"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_projects",
		Description: "List projects for the active or specified Clustta studio.",
		Annotations: readOnlyAnnotations("List Projects"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args studioArgs) (*mcp.CallToolResult, any, error) {
		out, err := clientWithStudio(base, args.Studio).ListProjects(ctx)
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(out)
	})

	type projectArgs struct {
		ProjectID string `json:"project_id" jsonschema:"Clustta project ID"`
		Studio    string `json:"studio,omitempty" jsonschema:"Optional studio name"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "get_workspace",
		Description: "Get project statuses and visible assets for a Clustta project.",
		Annotations: readOnlyAnnotations("Get Workspace"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args projectArgs) (*mcp.CallToolResult, any, error) {
		out, err := clientWithStudio(base, args.Studio).Workspace(ctx, args.ProjectID)
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(out)
	})

	type commandRunArgs struct {
		ProjectID string         `json:"project_id" jsonschema:"Clustta project ID"`
		Studio    string         `json:"studio,omitempty" jsonschema:"Optional studio name"`
		Args      map[string]any `json:"args,omitempty" jsonschema:"Scoped query or audit command arguments"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "query_entities",
		Description: "Query tracked or untracked project entities using a structured scope.",
		Annotations: readOnlyAnnotations("Query Entities"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args commandRunArgs) (*mcp.CallToolResult, any, error) {
		out, err := clientWithStudio(base, args.Studio).RunCommand(ctx, args.ProjectID, "query_entities", args.Args)
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(out)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "audit_entities",
		Description: "Audit project entities for missing metadata, assignments, or status issues.",
		Annotations: readOnlyAnnotations("Audit Entities"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args commandRunArgs) (*mcp.CallToolResult, any, error) {
		out, err := clientWithStudio(base, args.Studio).RunCommand(ctx, args.ProjectID, "audit_entities", args.Args)
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(out)
	})

	type assetArgs struct {
		ProjectID string `json:"project_id" jsonschema:"Clustta project ID"`
		AssetID   string `json:"asset_id" jsonschema:"Clustta asset ID"`
		Studio    string `json:"studio,omitempty" jsonschema:"Optional studio name"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_checkpoints",
		Description: "List checkpoint history for an asset.",
		Annotations: readOnlyAnnotations("List Checkpoints"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args assetArgs) (*mcp.CallToolResult, any, error) {
		var out any
		path := fmt.Sprintf("/v1/projects/%s/assets/%s/checkpoints", url.PathEscape(args.ProjectID), url.PathEscape(args.AssetID))
		if err := clientWithStudio(base, args.Studio).GetJSON(ctx, path, &out); err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(out)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_dependencies",
		Description: "List dependency edges for an asset.",
		Annotations: readOnlyAnnotations("List Dependencies"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args assetArgs) (*mcp.CallToolResult, any, error) {
		var out any
		path := fmt.Sprintf("/v1/projects/%s/assets/%s/dependencies", url.PathEscape(args.ProjectID), url.PathEscape(args.AssetID))
		if err := clientWithStudio(base, args.Studio).GetJSON(ctx, path, &out); err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(out)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_checkpoint_tags",
		Description: "List checkpoint tags (such as approved) for an asset.",
		Annotations: readOnlyAnnotations("List Checkpoint Tags"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args assetArgs) (*mcp.CallToolResult, any, error) {
		var out any
		path := fmt.Sprintf("/v1/projects/%s/assets/%s/checkpoint-tags", url.PathEscape(args.ProjectID), url.PathEscape(args.AssetID))
		if err := clientWithStudio(base, args.Studio).GetJSON(ctx, path, &out); err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(out)
	})
}

func registerMutationTools(srv *mcp.Server, base *bridgeclient.Client) {
	type createProjectArgs struct {
		Studio string `json:"studio" jsonschema:"Studio name or ID (use 'personal' for Personal studio)"`
		Name   string `json:"name" jsonschema:"New project name"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "create_project",
		Description: "Create and prepare a Clustta project, returning project_id, uri, and working_directory.",
		Annotations: mutatingAnnotations("Create Project", false),
	}, func(ctx context.Context, req *mcp.CallToolRequest, args createProjectArgs) (*mcp.CallToolResult, any, error) {
		job, err := base.CreateProject(ctx, args.Studio, args.Name, progressCallback(ctx, req))
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(json.RawMessage(job.Result))
	})

	type trackFileArgs struct {
		ProjectID           string `json:"project_id" jsonschema:"Clustta project ID"`
		Studio              string `json:"studio,omitempty" jsonschema:"Optional studio name"`
		FilePath            string `json:"file_path" jsonschema:"Path relative to working_directory or absolute path inside it"`
		Message             string `json:"message,omitempty" jsonschema:"Initial checkpoint message"`
		PreviewPath         string `json:"preview_path,omitempty" jsonschema:"Optional preview image path"`
		AssignToCurrentUser bool   `json:"assign_to_current_user,omitempty" jsonschema:"Assign the new asset to the active user"`
		Sync                *bool  `json:"sync,omitempty" jsonschema:"Optional remote sync override"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "track_file",
		Description: "Track a project file and create its initial v0001 checkpoint.",
		Annotations: mutatingAnnotations("Track File", false),
	}, func(ctx context.Context, req *mcp.CallToolRequest, args trackFileArgs) (*mcp.CallToolResult, any, error) {
		body := map[string]any{
			"filePath":            args.FilePath,
			"message":             args.Message,
			"previewPath":         args.PreviewPath,
			"assignToCurrentUser": args.AssignToCurrentUser,
		}
		if args.Sync != nil {
			body["sync"] = *args.Sync
		}
		path := fmt.Sprintf("/v1/projects/%s/assets", url.PathEscape(args.ProjectID))
		job, err := clientWithStudio(base, args.Studio).PostJob(ctx, path, body, progressCallback(ctx, req))
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(json.RawMessage(job.Result))
	})

	type checkpointArgs struct {
		ProjectID      string `json:"project_id" jsonschema:"Clustta project ID"`
		AssetID        string `json:"asset_id" jsonschema:"Clustta asset ID"`
		Studio         string `json:"studio,omitempty" jsonschema:"Optional studio name"`
		FilePath       string `json:"file_path" jsonschema:"Canonical file path matching the tracked asset"`
		Message        string `json:"message,omitempty" jsonschema:"Checkpoint message"`
		PreviewPath    string `json:"preview_path,omitempty" jsonschema:"Optional preview image path"`
		UseAsThumbnail bool   `json:"use_as_thumbnail,omitempty" jsonschema:"Use preview as asset thumbnail"`
		Sync           *bool  `json:"sync,omitempty" jsonschema:"Optional remote sync override"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "create_checkpoint",
		Description: "Create a new checkpoint for a tracked asset.",
		Annotations: mutatingAnnotations("Create Checkpoint", false),
	}, func(ctx context.Context, req *mcp.CallToolRequest, args checkpointArgs) (*mcp.CallToolResult, any, error) {
		body := map[string]any{
			"filePath":       args.FilePath,
			"message":        args.Message,
			"previewPath":    args.PreviewPath,
			"useAsThumbnail": args.UseAsThumbnail,
		}
		if args.Sync != nil {
			body["sync"] = *args.Sync
		}
		path := fmt.Sprintf("/v1/projects/%s/assets/%s/checkpoints", url.PathEscape(args.ProjectID), url.PathEscape(args.AssetID))
		job, err := clientWithStudio(base, args.Studio).PostJob(ctx, path, body, progressCallback(ctx, req))
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(json.RawMessage(job.Result))
	})

	type checkpointGroupArgs struct {
		ProjectID string         `json:"project_id" jsonschema:"Clustta project ID"`
		Studio    string         `json:"studio,omitempty" jsonschema:"Optional studio name"`
		Body      map[string]any `json:"body" jsonschema:"Checkpoint group request body per checkpoint-groups-v1.md"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "create_checkpoint_group",
		Description: "Create a multi-file checkpoint group in a Clustta project.",
		Annotations: mutatingAnnotations("Create Checkpoint Group", false),
	}, func(ctx context.Context, req *mcp.CallToolRequest, args checkpointGroupArgs) (*mcp.CallToolResult, any, error) {
		path := fmt.Sprintf("/v1/projects/%s/checkpoint-groups", url.PathEscape(args.ProjectID))
		job, err := clientWithStudio(base, args.Studio).PostJob(ctx, path, args.Body, progressCallback(ctx, req))
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(json.RawMessage(job.Result))
	})

	type statusArgs struct {
		ProjectID string `json:"project_id" jsonschema:"Clustta project ID"`
		AssetID   string `json:"asset_id" jsonschema:"Clustta asset ID"`
		Studio    string `json:"studio,omitempty" jsonschema:"Optional studio name"`
		StatusID  string `json:"status_id" jsonschema:"Target status ID"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "set_asset_status",
		Description: "Change the status of a single tracked asset.",
		Annotations: mutatingAnnotations("Set Asset Status", false),
	}, func(ctx context.Context, req *mcp.CallToolRequest, args statusArgs) (*mcp.CallToolResult, any, error) {
		path := fmt.Sprintf("/v1/projects/%s/assets/%s/status", url.PathEscape(args.ProjectID), url.PathEscape(args.AssetID))
		job, err := clientWithStudio(base, args.Studio).PostJob(ctx, path, map[string]any{"statusId": args.StatusID}, progressCallback(ctx, req))
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(json.RawMessage(job.Result))
	})

	type setTagArgs struct {
		ProjectID    string `json:"project_id" jsonschema:"Clustta project ID"`
		CheckpointID string `json:"checkpoint_id" jsonschema:"Checkpoint ID to tag"`
		Name         string `json:"name" jsonschema:"Tag name (e.g. approved)"`
		TagID        string `json:"tag_id,omitempty" jsonschema:"Optional existing tag ID to move or rename"`
		Studio       string `json:"studio,omitempty" jsonschema:"Optional studio name"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "set_checkpoint_tag",
		Description: "Create or move a checkpoint tag (such as approved) onto a checkpoint.",
		Annotations: mutatingAnnotations("Set Checkpoint Tag", false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args setTagArgs) (*mcp.CallToolResult, any, error) {
		var out any
		path := fmt.Sprintf("/v1/projects/%s/checkpoints/%s/tags", url.PathEscape(args.ProjectID), url.PathEscape(args.CheckpointID))
		if strings.TrimSpace(args.TagID) != "" {
			path += "/" + url.PathEscape(strings.TrimSpace(args.TagID))
		}
		if err := clientWithStudio(base, args.Studio).PostJSON(ctx, path, map[string]any{"name": args.Name}, &out); err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(out)
	})

	type depArgs struct {
		ProjectID      string `json:"project_id" jsonschema:"Clustta project ID"`
		AssetID        string `json:"asset_id" jsonschema:"Target Clustta asset ID"`
		DependencyID   string `json:"dependency_id" jsonschema:"Dependency asset ID"`
		Studio         string `json:"studio,omitempty" jsonschema:"Optional studio name"`
		ResolutionMode string `json:"resolution_mode,omitempty" jsonschema:"floating, pinned, or tagged"`
		CheckpointID   string `json:"checkpoint_id,omitempty" jsonschema:"Optional checkpoint ID for pinned selector"`
		TagID          string `json:"asset_checkpoint_tag_id,omitempty" jsonschema:"Optional checkpoint tag ID for tagged selector"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "manage_dependencies",
		Description: "Add a selector-aware dependency edge to a tracked asset.",
		Annotations: mutatingAnnotations("Manage Dependencies", false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args depArgs) (*mcp.CallToolResult, any, error) {
		var out any
		path := fmt.Sprintf("/v1/projects/%s/assets/%s/dependencies", url.PathEscape(args.ProjectID), url.PathEscape(args.AssetID))
		body := map[string]any{
			"dependency_id":           args.DependencyID,
			"resolution_mode":         args.ResolutionMode,
			"checkpoint_id":           args.CheckpointID,
			"asset_checkpoint_tag_id": args.TagID,
		}
		if err := clientWithStudio(base, args.Studio).PostJSON(ctx, path, body, &out); err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(out)
	})

	type assetOpArgs struct {
		ProjectID string `json:"project_id" jsonschema:"Clustta project ID"`
		AssetID   string `json:"asset_id" jsonschema:"Clustta asset ID"`
		Studio    string `json:"studio,omitempty" jsonschema:"Optional studio name"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "sync_asset",
		Description: "Synchronize an asset with the studio remote server.",
		Annotations: mutatingAnnotations("Sync Asset", false),
	}, func(ctx context.Context, req *mcp.CallToolRequest, args assetOpArgs) (*mcp.CallToolResult, any, error) {
		path := fmt.Sprintf("/v1/projects/%s/assets/%s/sync", url.PathEscape(args.ProjectID), url.PathEscape(args.AssetID))
		job, err := clientWithStudio(base, args.Studio).PostJob(ctx, path, map[string]any{}, progressCallback(ctx, req))
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(json.RawMessage(job.Result))
	})

	type buildAssetArgs struct {
		ProjectID     string `json:"project_id" jsonschema:"Clustta project ID"`
		AssetID       string `json:"asset_id" jsonschema:"Clustta asset ID"`
		Studio        string `json:"studio,omitempty" jsonschema:"Optional studio name"`
		AllowModified bool   `json:"allow_modified,omitempty" jsonschema:"Explicitly allow overwriting locally modified dependencies"`
		DryRun        bool   `json:"dry_run,omitempty" jsonschema:"Return the dependency build plan without writing files"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "build_asset",
		Description: "Resolve the dependency build plan and fetch/build all dependencies required for an asset.",
		Annotations: mutatingAnnotations("Build Asset", false),
	}, func(ctx context.Context, req *mcp.CallToolRequest, args buildAssetArgs) (*mcp.CallToolResult, any, error) {
		c := clientWithStudio(base, args.Studio)
		var plan map[string]any
		planPath := fmt.Sprintf("/v1/projects/%s/assets/%s/build-plan", url.PathEscape(args.ProjectID), url.PathEscape(args.AssetID))
		if err := c.GetJSON(ctx, planPath, &plan); err != nil {
			return toolErrorResult(err), nil, nil
		}
		if args.DryRun {
			return jsonResult(plan)
		}
		fp, _ := plan["plan_fingerprint"].(string)
		if fp == "" {
			return toolErrorResult(errors.New("build-plan did not return plan_fingerprint")), nil, nil
		}
		body := map[string]any{"plan_fingerprint": fp, "allow_modified": args.AllowModified}
		path := fmt.Sprintf("/v1/projects/%s/assets/%s/build", url.PathEscape(args.ProjectID), url.PathEscape(args.AssetID))
		job, err := c.PostJob(ctx, path, body, progressCallback(ctx, req))
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(json.RawMessage(job.Result))
	})

	type getLatestArgs struct {
		ProjectID     string `json:"project_id" jsonschema:"Clustta project ID"`
		AssetID       string `json:"asset_id" jsonschema:"Clustta asset ID"`
		Studio        string `json:"studio,omitempty" jsonschema:"Optional studio name"`
		AllowModified bool   `json:"allow_modified,omitempty" jsonschema:"Explicitly allow overwriting locally modified files"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "get_latest",
		Description: "Fetch the latest checkpoint of an asset. Refuses to overwrite locally modified files unless allow_modified is true.",
		Annotations: mutatingAnnotations("Get Latest", true),
	}, func(ctx context.Context, req *mcp.CallToolRequest, args getLatestArgs) (*mcp.CallToolResult, any, error) {
		path := fmt.Sprintf("/v1/projects/%s/assets/%s/get-latest", url.PathEscape(args.ProjectID), url.PathEscape(args.AssetID))
		job, err := clientWithStudio(base, args.Studio).PostJob(ctx, path, map[string]any{"allow_modified": args.AllowModified}, progressCallback(ctx, req))
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(json.RawMessage(job.Result))
	})

	type revertArgs struct {
		ProjectID     string `json:"project_id" jsonschema:"Clustta project ID"`
		AssetID       string `json:"asset_id" jsonschema:"Clustta asset ID"`
		CheckpointID  string `json:"checkpoint_id" jsonschema:"Checkpoint ID to revert to"`
		Studio        string `json:"studio,omitempty" jsonschema:"Optional studio name"`
		AllowModified bool   `json:"allow_modified,omitempty" jsonschema:"Explicitly allow overwriting locally modified files"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "revert_asset",
		Description: "Revert an asset to a prior checkpoint. Refuses to overwrite locally modified files unless allow_modified is true.",
		Annotations: mutatingAnnotations("Revert Asset", true),
	}, func(ctx context.Context, req *mcp.CallToolRequest, args revertArgs) (*mcp.CallToolResult, any, error) {
		path := fmt.Sprintf("/v1/projects/%s/assets/%s/revert", url.PathEscape(args.ProjectID), url.PathEscape(args.AssetID))
		body := map[string]any{"checkpointId": args.CheckpointID, "allow_modified": args.AllowModified}
		job, err := clientWithStudio(base, args.Studio).PostJob(ctx, path, body, progressCallback(ctx, req))
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(json.RawMessage(job.Result))
	})
}

func registerBatchTools(srv *mcp.Server, base *bridgeclient.Client) {
	type emptyArgs struct{}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_batch_commands",
		Description: "List registered scoped query and batch commands available via Bridge.",
		Annotations: readOnlyAnnotations("List Batch Commands"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyArgs) (*mcp.CallToolResult, any, error) {
		out, err := base.ListCommands(ctx)
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(out)
	})

	type planArgs struct {
		ProjectID string         `json:"project_id" jsonschema:"Clustta project ID"`
		Command   string         `json:"command" jsonschema:"Batch command name"`
		Studio    string         `json:"studio,omitempty" jsonschema:"Optional studio name"`
		Args      map[string]any `json:"args" jsonschema:"Structured command arguments including scope"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "plan_batch_command",
		Description: "Create an immutable dry-run plan for a batch command without mutating project state.",
		Annotations: readOnlyAnnotations("Plan Batch Command"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args planArgs) (*mcp.CallToolResult, any, error) {
		out, err := clientWithStudio(base, args.Studio).PlanCommand(ctx, args.ProjectID, args.Command, args.Args)
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(out)
	})

	type executeArgs struct {
		ProjectID    string   `json:"project_id" jsonschema:"Clustta project ID"`
		Command      string   `json:"command" jsonschema:"Batch command name"`
		PlanID       string   `json:"plan_id" jsonschema:"plan_id returned by plan_batch_command"`
		SelectedKeys []string `json:"selected_keys,omitempty" jsonschema:"Optional subset of change keys to apply"`
		Sync         bool     `json:"sync,omitempty" jsonschema:"Optionally sync project after local execution"`
		Studio       string   `json:"studio,omitempty" jsonschema:"Optional studio name"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "execute_batch_plan",
		Description: "Execute a previously reviewed batch plan. Local-only by default unless sync is true.",
		Annotations: mutatingAnnotations("Execute Batch Plan", true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args executeArgs) (*mcp.CallToolResult, any, error) {
		out, err := clientWithStudio(base, args.Studio).ExecuteCommand(ctx, args.ProjectID, args.Command, args.PlanID, args.SelectedKeys, args.Sync)
		if err != nil {
			return toolErrorResult(err), nil, nil
		}
		return jsonResult(out)
	})
}

func registerResources(srv *mcp.Server, base *bridgeclient.Client) {
	srv.AddResource(&mcp.Resource{
		URI:         "clustta://bootstrap",
		Name:        "bootstrap",
		Description: "Clustta Bridge bootstrap metadata including studios, projects, and detected DCC executables.",
		MIMEType:    "application/json",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		data, err := base.Bootstrap(ctx)
		if err != nil {
			return nil, err
		}
		encoded, _ := json.Marshal(data)
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      req.Params.URI,
				MIMEType: "application/json",
				Text:     string(encoded),
			}},
		}, nil
	})

	srv.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "clustta://projects/{projectId}/workspace",
		Name:        "project_workspace",
		Description: "Statuses and visible assets for a Clustta project.",
		MIMEType:    "application/json",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		trimmed := strings.TrimPrefix(req.Params.URI, "clustta://projects/")
		projectID := strings.TrimSuffix(trimmed, "/workspace")
		if projectID == "" || projectID == trimmed {
			return nil, fmt.Errorf("invalid workspace resource URI: %s", req.Params.URI)
		}
		data, err := base.Workspace(ctx, projectID)
		if err != nil {
			return nil, err
		}
		encoded, _ := json.Marshal(data)
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      req.Params.URI,
				MIMEType: "application/json",
				Text:     string(encoded),
			}},
		}, nil
	})
}
