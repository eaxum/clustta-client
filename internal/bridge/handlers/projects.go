package handlers

import (
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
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
	localDotClusttaMu.Lock()
	localDotClusttaDBs = map[string]string{}
	localDotClusttaMu.Unlock()
}

var (
	localDotClusttaMu  sync.RWMutex
	localDotClusttaDBs = map[string]string{}
)

func rememberLocalDotClustta(projectID, dbPath string) {
	if projectID == "" || dbPath == "" {
		return
	}
	localDotClusttaMu.Lock()
	localDotClusttaDBs[projectID] = dbPath
	localDotClusttaMu.Unlock()
}

func lookupLocalDotClustta(projectID string) (string, bool) {
	localDotClusttaMu.RLock()
	dbPath, ok := localDotClusttaDBs[projectID]
	localDotClusttaMu.RUnlock()
	return dbPath, ok
}

// findLocalDotClusttaDB walks up from startPath looking for <dir>/.clustta/*.clst.
func findLocalDotClusttaDB(startPath string) (string, string, bool) {
	dir := canonicalPath(startPath)
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		dir = filepath.Dir(dir)
	}
	for {
		dotDir := filepath.Join(dir, ".clustta")
		entries, err := os.ReadDir(dotDir)
		if err == nil {
			matches := make([]string, 0, len(entries))
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".clst") {
					continue
				}
				matches = append(matches, filepath.Join(dotDir, e.Name()))
			}
			if len(matches) > 0 {
				sort.Strings(matches)
				return dir, matches[0], true
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", false
		}
		dir = parent
	}
}

func slugifyRef(value string) string {
	s := strings.ToLower(strings.TrimSpace(value))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, " ", "-")
	return s
}

func matchesProjectRef(project repository.ProjectInfo, ref string) bool {
	if project.Id == ref || strings.EqualFold(project.Name, ref) {
		return true
	}
	return slugifyRef(project.Name) == slugifyRef(ref)
}

func resolveStudioRefName(ref string) string {
	studios, err := listStudiosCached(false)
	if err != nil {
		return ref
	}
	wantSlug := slugifyRef(ref)
	for _, s := range studios {
		if strings.EqualFold(s.Id, ref) || strings.EqualFold(s.Name, ref) || slugifyRef(s.Name) == wantSlug {
			return s.Name
		}
	}
	return ref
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
		projects, err = getNamedStudioProjects(resolveStudioRefName(studioName), false)
	}
	if err != nil {
		projects = nil
	}
	for _, project := range projects {
		if !matchesProjectRef(project, projectID) {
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
	if dbPath, ok := lookupLocalDotClustta(projectID); ok {
		if _, statErr := os.Stat(dbPath); statErr == nil {
			user, userErr := auth_service.GetActiveUser()
			if userErr != nil {
				return repository.ProjectInfo{}, userErr
			}
			project, infoErr := repository.GetProjectInfo(dbPath, user)
			if infoErr == nil && matchesProjectRef(project, projectID) {
				project.IsDownloaded = true
				return project, nil
			}
		}
	}
	localDotClusttaMu.RLock()
	candidates := make([]string, 0, len(localDotClusttaDBs))
	for _, p := range localDotClusttaDBs {
		candidates = append(candidates, p)
	}
	localDotClusttaMu.RUnlock()
	if len(candidates) > 0 {
		if user, userErr := auth_service.GetActiveUser(); userErr == nil {
			for _, dbPath := range candidates {
				if _, statErr := os.Stat(dbPath); statErr != nil {
					continue
				}
				project, infoErr := repository.GetProjectInfo(dbPath, user)
				if infoErr == nil && matchesProjectRef(project, projectID) {
					project.IsDownloaded = true
					return project, nil
				}
			}
		}
	}
	if err != nil {
		return repository.ProjectInfo{}, err
	}
	return repository.ProjectInfo{}, errProjectNotFound
}
