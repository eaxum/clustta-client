package handlers

import (
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"clustta/internal/auth_service"
	"clustta/internal/project_index"
	"clustta/internal/repository"
	"clustta/internal/repository/sync_service"
	"clustta/internal/settings"
)

var errProjectNotFound = errors.New("project not found")

const projectCacheTTL = 5 * time.Minute

// projectResponse is the JSON shape returned for each project.
type projectResponse struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Uri              string `json:"uri"`
	WorkingDirectory string `json:"working_directory"`
	IsDownloaded     bool   `json:"is_downloaded"`
	IsTracked        bool   `json:"is_tracked"`
}

// activeProjectState holds the currently selected project in memory.
var (
	activeProjectMu sync.RWMutex
	activeProject   *repository.ProjectInfo
)

// ListProjects returns projects for the active studio.
func ListProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := getStudioProjects(refreshRequested(r))
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	result := make([]projectResponse, 0, len(projects))
	for _, p := range projects {
		result = append(result, projectResponse{
			ID:               p.Id,
			Name:             p.Name,
			Uri:              p.Uri,
			WorkingDirectory: p.WorkingDirectory,
			IsDownloaded:     p.IsDownloaded,
			IsTracked:        p.IsTracked,
		})
	}

	jsonResponse(w, http.StatusOK, result)
}

// GetActiveProject returns the currently selected project.
func GetActiveProject(w http.ResponseWriter, r *http.Request) {
	activeProjectMu.RLock()
	defer activeProjectMu.RUnlock()

	if activeProject == nil {
		jsonResponse(w, http.StatusOK, nil)
		return
	}

	jsonResponse(w, http.StatusOK, projectResponse{
		ID:               activeProject.Id,
		Name:             activeProject.Name,
		Uri:              activeProject.Uri,
		WorkingDirectory: activeProject.WorkingDirectory,
		IsDownloaded:     activeProject.IsDownloaded,
		IsTracked:        activeProject.IsTracked,
	})
}

// SwitchProject sets the active project by URI.
func SwitchProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Uri string `json:"uri"`
	}
	if err := decodeBody(r, &body); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.Uri == "" {
		jsonError(w, http.StatusBadRequest, "uri is required")
		return
	}

	projects, err := listStudioProjects()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	var found *repository.ProjectInfo
	for i := range projects {
		if projects[i].Uri == body.Uri {
			found = &projects[i]
			break
		}
	}
	if found == nil {
		jsonError(w, http.StatusNotFound, "project not found")
		return
	}

	activeProjectMu.Lock()
	activeProject = found
	activeProjectMu.Unlock()

	jsonResponse(w, http.StatusOK, map[string]string{"status": "ok"})
}

func listStudioProjects() ([]repository.ProjectInfo, error) {
	return getStudioProjects(false)
}

func getStudioProjects(force bool) ([]repository.ProjectInfo, error) {
	studioName, err := settings.GetLastStudio()
	if err != nil {
		return nil, err
	}
	if studioName == "" {
		return nil, errors.New("no active studio selected")
	}
	return getNamedStudioProjects(studioName, force)
}

func getNamedStudioProjects(studioName string, force bool) ([]repository.ProjectInfo, error) {
	if studioName == "" {
		return nil, errors.New("no active studio selected")
	}
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return nil, err
	}
	studios, err := listStudiosCached(false)
	if err != nil {
		return nil, err
	}
	for _, studio := range studios {
		if studio.Name != studioName {
			continue
		}
		if !force {
			snapshot, err := projectindex.ReadCachedStudioProjects(user.Id, studio.Id, studio.Name)
			if err != nil {
				return nil, err
			}
			refreshedAt, _ := time.Parse(time.RFC3339Nano, snapshot.AttemptedAt)
			if snapshot.Available && time.Since(refreshedAt) < projectCacheTTL {
				return snapshot.Projects, nil
			}
		}
		return sync_service.GetStudioProjects(user, studio.Url, studio.Name, studio.HostingMode, studio.Id)
	}
	return nil, errProjectNotFound
}

// WarmDCCCache prepares project context before a DCC requests it.
func WarmDCCCache() {
	if err := projectindex.EnsureLocalProjects(); err != nil {
		log.Printf("Failed to build local project index: %v", err)
	}
	_, _ = getStudioProjects(false)
}

// ResetDCCCache releases account-scoped Bridge state.
func ResetDCCCache() {
	projectindex.Reset()
	activeProjectMu.Lock()
	activeProject = nil
	activeProjectMu.Unlock()
}

func resolveProject(
	projectID string,
	studioName string,
) (repository.ProjectInfo, error) {
	var projects []repository.ProjectInfo
	var err error
	if studioName == "" {
		projects, err = listStudioProjects()
	} else {
		projects, err = getNamedStudioProjects(studioName, false)
	}
	if err != nil {
		return repository.ProjectInfo{}, err
	}
	for _, project := range projects {
		if project.Id != projectID {
			continue
		}
		if !project.IsDownloaded {
			return repository.ProjectInfo{}, errProjectNotFound
		}
		user, err := auth_service.GetActiveUser()
		if err != nil {
			return repository.ProjectInfo{}, err
		}
		visible, err := projectindex.VerifyLocalProject(project.Uri, user.Id, project.Id)
		if err != nil {
			return repository.ProjectInfo{}, err
		}
		if !visible {
			return repository.ProjectInfo{}, errProjectNotFound
		}
		return project, nil
	}
	return repository.ProjectInfo{}, errProjectNotFound
}
