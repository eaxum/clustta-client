package handlers

import (
	"errors"
	"net/http"
	"strings"

	"clustta/internal/agent/commands"
	"clustta/internal/auth_service"
	"clustta/internal/repository/sync_service"
	"clustta/internal/utils"
	"clustta/services"
)

type commandDefinitionResponse struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
	Permission  string                 `json:"permission,omitempty"`
	Risk        string                 `json:"risk,omitempty"`
	Mode        string                 `json:"mode"`
}

type commandArgsRequest struct {
	Args map[string]interface{} `json:"args"`
}

type commandExecuteRequest struct {
	Command      string   `json:"command"`
	PlanID       string   `json:"plan_id"`
	SelectedKeys []string `json:"selected_keys,omitempty"`
	Sync         bool     `json:"sync,omitempty"`
}

// V1ListCommands returns registered non-UI scoped commands.
func V1ListCommands(w http.ResponseWriter, _ *http.Request) {
	defs := commands.Definitions()
	out := make([]commandDefinitionResponse, 0, len(defs))
	for _, def := range defs {
		mode := "planned"
		if def.Direct != nil {
			mode = "direct"
		}
		out = append(out, commandDefinitionResponse{
			Name:        def.Name,
			Description: def.Description,
			Parameters:  def.Parameters,
			Permission:  def.Permission,
			Risk:        def.Risk,
			Mode:        mode,
		})
	}
	jsonResponse(w, http.StatusOK, out)
}

// V1RunCommand executes a direct read-only command against a project.
func V1RunCommand(w http.ResponseWriter, r *http.Request) {
	project, ok := requestProject(w, r)
	if !ok {
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	def, exists := commands.DefinitionFor(name)
	if !exists {
		jsonError(w, http.StatusNotFound, "unknown command")
		return
	}
	if def.Direct == nil {
		jsonError(w, http.StatusBadRequest, "command requires plan and execute")
		return
	}
	var body commandArgsRequest
	if err := decodeBody(r, &body); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.Args == nil {
		body.Args = map[string]interface{}{}
	}
	result, err := commands.ExecuteDirect(project.Uri, name, body.Args)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, result)
}

// V1PlanCommand prepares a scoped immutable plan without mutating project state.
func V1PlanCommand(w http.ResponseWriter, r *http.Request) {
	project, ok := requestProject(w, r)
	if !ok {
		return
	}
	studio, err := studioForRequest(r)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	user, err := auth_service.GetActiveUser()
	if err != nil {
		jsonError(w, http.StatusUnauthorized, err.Error())
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	def, exists := commands.DefinitionFor(name)
	if !exists {
		jsonError(w, http.StatusNotFound, "unknown command")
		return
	}
	if def.Plan == nil {
		jsonError(w, http.StatusBadRequest, "command is direct read-only and does not support planning")
		return
	}
	var body commandArgsRequest
	if err := decodeBody(r, &body); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.Args == nil {
		body.Args = map[string]interface{}{}
	}
	plan, err := commands.PrepareScoped(user.Id, studio, project.Id, project.Uri, name, body.Args)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(strings.ToLower(err.Error()), "permission denied") {
			status = http.StatusForbidden
		}
		jsonError(w, status, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, plan)
}

// V1ExecuteCommand executes a previously planned command scoped to the caller.
func V1ExecuteCommand(w http.ResponseWriter, r *http.Request) {
	project, ok := requestProject(w, r)
	if !ok {
		return
	}
	studio, err := studioForRequest(r)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	user, err := auth_service.GetActiveUser()
	if err != nil {
		jsonError(w, http.StatusUnauthorized, err.Error())
		return
	}
	var body commandExecuteRequest
	if err := decodeBody(r, &body); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	body.Command = strings.TrimSpace(body.Command)
	body.PlanID = strings.TrimSpace(body.PlanID)
	if body.Command == "" || body.PlanID == "" {
		jsonError(w, http.StatusBadRequest, "command and plan_id are required")
		return
	}
	if _, ok := requiredOperationKey(w, r, project.Id, body.PlanID, "commands.execute"); !ok {
		return
	}
	result, err := commands.ExecutePreparedScoped(
		r.Context(),
		user.Id,
		studio,
		project.Id,
		project.Uri,
		body.Command,
		body.PlanID,
		body.SelectedKeys,
	)
	if err != nil {
		switch {
		case errors.Is(err, commands.ErrPlanNotFound):
			jsonError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, commands.ErrPlanScopeMismatch), errors.Is(err, commands.ErrPlanStale):
			jsonError(w, http.StatusConflict, err.Error())
		default:
			jsonError(w, http.StatusBadRequest, err.Error())
		}
		return
	}

	services.EmitProjectDataChanged(services.ProjectDataChange{
		ProjectID:  project.Id,
		ProjectURI: project.Uri,
		Changes:    []string{services.ProjectChangeAssetState},
	})

	if body.Sync {
		remoteURL, resolveErr := utils.ResolveProjectRemoteURL(project.Uri)
		if resolveErr != nil {
			result.Errors = append(result.Errors, resolveErr.Error())
		} else if remoteURL != "" {
			syncService := &services.SyncService{}
			if syncErr := syncService.SyncData(project.Uri, remoteURL, false, sync_service.SyncOptions{}); syncErr != nil {
				result.Errors = append(result.Errors, syncErr.Error())
			} else {
				result.LocalOnly = false
				result.RequiresSync = false
			}
		}
	}

	jsonResponse(w, http.StatusOK, result)
}
