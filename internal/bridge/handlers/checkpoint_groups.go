package handlers

import (
	"context"
	"net/http"
	"strings"

	"clustta/services"
)

func V1PreviewCheckpointGroup(w http.ResponseWriter, r *http.Request) {
	project, ok := requestProject(w, r)
	if !ok {
		return
	}
	var body services.CheckpointGroupRequest
	if err := decodeBody(r, &body); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	job := startJob("checkpoint-group-preview", "", false, func(update func(string, int)) (any, error) {
		update("Reviewing selected file contents and permissions", 10)
		entries, err := services.PreviewCheckpointGroup(project.Uri, body.Entries)
		if err != nil {
			return nil, err
		}
		return services.CheckpointGroupRequest{Message: body.Message, Entries: entries}, nil
	})
	jsonResponse(w, http.StatusAccepted, job)
}

func V1CreateCheckpointGroup(w http.ResponseWriter, r *http.Request) {
	project, ok := requestProject(w, r)
	if !ok {
		return
	}
	var body services.CheckpointGroupRequest
	if err := decodeBody(r, &body); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(body.Entries) == 0 || len(body.Entries) > services.MaxCheckpointGroupFiles {
		jsonError(w, http.StatusBadRequest, "select between 1 and 512 paths")
		return
	}
	key, ok := requiredOperationKey(w, r, project.Id, "", "checkpoint-group")
	if !ok {
		return
	}
	body.Message = strings.TrimSpace(body.Message)
	ctx, cancel := context.WithCancel(context.Background())
	// The durable receipt checks request content; do not deduplicate by key in memory.
	job := startJobWithCancel("checkpoint-group", "", true, cancel, func(update func(string, int)) (any, error) {
		defer cancel()
		result, err := services.CreateCheckpointGroup(ctx, project.Uri, key, body, update)
		if err != nil {
			return nil, err
		}
		for _, entry := range result.Entries {
			emitAssetDataChanged(project, entry.AssetID, services.ProjectChangeAssetState, services.ProjectChangeCheckpoints)
		}
		return result, nil
	})
	jsonResponse(w, http.StatusAccepted, job)
}
