package sync_service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"clustta/internal/auth_service"
	"clustta/internal/constants"
	"clustta/internal/project_index"
	"clustta/internal/projecthttp"
	"clustta/internal/repository"
	"clustta/internal/repository/migrations"
	"clustta/internal/settings"
	"clustta/internal/utils"
)

const (
	maxListingWorkers         = 6
	listingTimeout            = 20 * time.Second
	sharedPersonalHostingMode = "shared_personal"
	sharedPersonalIDPrefix    = "shared-user:"
)

func sharedOwnerIDFromStudio(hostingMode, studioID string) string {
	if hostingMode != sharedPersonalHostingMode {
		return ""
	}
	return strings.TrimPrefix(studioID, sharedPersonalIDPrefix)
}

func personalRemoteOwnerID(remoteURL string) string {
	trimmed := strings.TrimSpace(remoteURL)
	if trimmed == "" {
		return ""
	}
	const marker = "/user/"
	idx := strings.Index(trimmed, marker)
	if idx == -1 {
		return ""
	}
	rest := trimmed[idx+len(marker):]
	slash := strings.IndexByte(rest, '/')
	if slash <= 0 {
		return ""
	}
	return rest[:slash]
}

func filterLocalListingsForPersonalScope(listings []projectindex.LocalListing, userID, sharedOwnerID string) []projectindex.LocalListing {
	filtered := make([]projectindex.LocalListing, 0, len(listings))
	for _, entry := range listings {
		ownerID := personalRemoteOwnerID(entry.Project.Remote)
		if sharedOwnerID != "" {
			if ownerID == sharedOwnerID {
				filtered = append(filtered, entry)
			}
			continue
		}
		if ownerID == "" || ownerID == userID {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

func filterDiscoveredPersonalProjects(discovered []serverProject, userID, sharedOwnerID string) []serverProject {
	filtered := make([]serverProject, 0, len(discovered))
	for _, project := range discovered {
		if sharedOwnerID != "" {
			if project.OwnerId == sharedOwnerID {
				filtered = append(filtered, project)
			}
			continue
		}
		if project.OwnerId == "" || project.OwnerId == userID {
			filtered = append(filtered, project)
		}
	}
	return filtered
}

type remoteListing struct {
	projects []repository.ProjectInfo
	revoked  bool
	err      error
}

func GetStudioProjects(user auth_service.User, studioURL, studioName, hostingMode, studioID string) ([]repository.ProjectInfo, error) {
	snapshot, err := RefreshStudioProjects(context.Background(), user, studioURL, studioName, hostingMode, studioID)
	return snapshot.Projects, err
}

func RefreshStudioProjects(ctx context.Context, user auth_service.User, studioURL, studioName, hostingMode, studioID string) (projectindex.StudioProjectsSnapshot, error) {
	account, err := auth_service.GetActiveAccountToken()
	if err != nil {
		return projectindex.StudioProjectsSnapshot{}, err
	}
	if account.User.Id != user.Id {
		return projectindex.StudioProjectsSnapshot{}, errors.New("active account changed during studio refresh")
	}
	refresh, previous, err := projectindex.BeginStudioRefresh(user.Id, studioID, studioName)
	if err != nil {
		return projectindex.StudioProjectsSnapshot{}, err
	}
	sharedOwnerID := sharedOwnerIDFromStudio(hostingMode, studioID)
	isPersonalScope := studioName == "Personal" || sharedOwnerID != ""
	root, err := studioProjectDirectory(studioName, hostingMode)
	if err != nil {
		return projectindex.StudioProjectsSnapshot{}, err
	}
	remoteBaseURL := studioURL
	if hostingMode == "cloud" && studioName != "Personal" {
		remoteBaseURL = constants.HOST + "/studio/" + studioID
	}
	remoteResult := make(chan remoteListing, 1)
	go func() {
		remoteResult <- fetchRemoteListing(ctx, account, studioName, hostingMode, studioID, remoteBaseURL, root)
	}()
	local, localErr := scanLocalListings(ctx, root, remoteBaseURL, studioName, user, previous)
	if err = ctx.Err(); err != nil {
		return projectindex.StudioProjectsSnapshot{}, err
	}
	if isPersonalScope {
		local = filterLocalListingsForPersonalScope(local, user.Id, sharedOwnerID)
	}
	remote := <-remoteResult
	if err = ctx.Err(); err != nil {
		return projectindex.StudioProjectsSnapshot{}, err
	}
	refreshErr := errors.Join(remote.err, localErr)
	result := projectindex.StudioRefreshResult{
		Remote: remote.projects, RemoteSuccess: remote.err == nil, Revoked: remote.revoked,
		Local: local, LocalRoot: root, LocalSuccess: localErr == nil, PreviousLocal: previous,
	}
	if refreshErr != nil {
		result.RefreshError = refreshErr.Error()
	}
	snapshot, err := projectindex.FinishStudioRefresh(refresh, result)
	if err != nil {
		return snapshot, err
	}
	if studioName == "Personal" && sharedOwnerID == "" {
		untracked, err := untrackedPersonalProjects(snapshot.Projects)
		if err != nil {
			log.Printf("Failed to list untracked projects: %v", err)
		} else {
			snapshot.Projects = append(snapshot.Projects, untracked...)
		}
	}
	return snapshot, nil
}

func studioProjectDirectory(studioName, hostingMode string) (string, error) {
	if studioName == "Personal" || hostingMode == sharedPersonalHostingMode {
		return settings.GetProjectDirectory()
	}
	if !filepath.IsLocal(studioName) || filepath.Base(studioName) != studioName || studioName == "." {
		return "", errors.New("invalid studio name")
	}
	root, err := settings.GetSharedProjectDirectory()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(root) == "" {
		return "", errors.New("shared project directory is not configured")
	}
	return filepath.Join(root, studioName), nil
}

type serverProject struct {
	ProjectId   string `json:"project_id"`
	ProjectName string `json:"project_name"`
	OwnerId     string `json:"owner_id"`
	OwnerName   string `json:"owner_name"`
	Role        string `json:"role"`
}

func fetchRemoteListing(ctx context.Context, account auth_service.AccountToken, studioName, hostingMode, studioID, remoteBaseURL, root string) remoteListing {
	sharedOwnerID := sharedOwnerIDFromStudio(hostingMode, studioID)
	personal := studioName == "Personal" || sharedOwnerID != ""
	if personal && account.IsOffline() {
		return remoteListing{}
	}
	if !personal && !utils.IsValidURL(remoteBaseURL) {
		return remoteListing{err: errors.New("studio URL is unavailable")}
	}
	endpoint := strings.TrimRight(remoteBaseURL, "/") + "/projects"
	if personal {
		endpoint = constants.HOST + "/user/projects"
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return remoteListing{err: err}
	}
	request.Header.Set("Clustta-Agent", constants.USER_AGENT)
	if account.SessionId != "" {
		request.Header.Set("Authorization", "Bearer "+account.SessionId)
	}
	response, err := projecthttp.New(&http.Client{Timeout: listingTimeout}).Do(request)
	if err != nil {
		return remoteListing{err: err}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return remoteListing{revoked: response.StatusCode == http.StatusForbidden, err: fmt.Errorf("studio project listing returned HTTP %d", response.StatusCode)}
	}
	var projects []repository.ProjectInfo
	decoder := json.NewDecoder(response.Body)
	if personal {
		var discovered []serverProject
		if err = decoder.Decode(&discovered); err != nil {
			return remoteListing{err: err}
		}
		for _, project := range filterDiscoveredPersonalProjects(discovered, account.User.Id, sharedOwnerID) {
			projects = append(projects, repository.ProjectInfo{
				Id: project.ProjectId, Name: project.ProjectName, OwnerName: project.OwnerName, Role: project.Role,
				Remote: constants.HOST + "/user/" + project.OwnerId + "/" + project.ProjectName,
			})
		}
	} else if err = decoder.Decode(&projects); err != nil {
		return remoteListing{err: err}
	}
	for i := range projects {
		project := &projects[i]
		if project.Id == "" || !filepath.IsLocal(project.Name) || filepath.Base(project.Name) != project.Name || project.Name == "." {
			return remoteListing{err: errors.New("invalid remote project identity")}
		}
		if !personal {
			project.Remote = strings.TrimRight(remoteBaseURL, "/") + "/" + project.Name
		}
		project.Uri = filepath.Join(root, project.Name+".clst")
		project.HasRemote = true
		project.IsTracked = true
		project.Valid = true
		project.IsDownloaded = false
		project.IsUnsynced = false
	}
	return remoteListing{projects: projects}
}

func scanLocalListings(ctx context.Context, root, remoteBaseURL, studioName string, user auth_service.User, previous []projectindex.LocalListing) ([]projectindex.LocalListing, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("project directory is not configured")
	}
	canonicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	canonicalRoot, err = filepath.Abs(canonicalRoot)
	if err != nil {
		return nil, err
	}
	files, err := os.ReadDir(canonicalRoot)
	if err != nil {
		return nil, err
	}
	cached := make(map[string]projectindex.LocalListing, len(previous))
	for _, entry := range previous {
		cached[entry.DatabasePath] = entry
	}
	jobs := make(chan string, len(files))
	for _, file := range files {
		if !file.IsDir() && strings.EqualFold(filepath.Ext(file.Name()), ".clst") {
			jobs <- filepath.Join(canonicalRoot, file.Name())
		}
	}
	close(jobs)
	results := make(chan projectindex.LocalListing, len(files))
	var workers sync.WaitGroup
	workerCount := min(maxListingWorkers, len(jobs))
	for i := 0; i < workerCount; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for path := range jobs {
				if ctx.Err() != nil {
					return
				}
				entry, err := readLocalListing(path, canonicalRoot, remoteBaseURL, studioName, user, cached)
				if err != nil {
					log.Printf("Failed to inspect project listing %s: %v", path, err)
					continue
				}
				results <- entry
			}
		}()
	}
	workers.Wait()
	close(results)
	listings := make([]projectindex.LocalListing, 0, len(results))
	for entry := range results {
		listings = append(listings, entry)
	}
	return listings, ctx.Err()
}

func readLocalListing(path, root, remoteBaseURL, studioName string, user auth_service.User, cached map[string]projectindex.LocalListing) (projectindex.LocalListing, error) {
	canonical, fingerprint, err := projectindex.LocalFingerprint(path)
	if err != nil {
		return projectindex.LocalListing{}, err
	}
	relative, err := filepath.Rel(root, canonical)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return projectindex.LocalListing{}, errors.New("project database is outside the configured studio directory")
	}
	if previous, ok := cached[canonical]; ok && previous.Project.Id != "" && previous.Fingerprint == fingerprint {
		return previous, nil
	}
	project, err := readLocalStudioProject(canonical, remoteBaseURL, studioName, user)
	if err != nil {
		return projectindex.LocalListing{}, err
	}
	_, after, err := projectindex.LocalFingerprint(canonical)
	if err != nil {
		return projectindex.LocalListing{}, err
	}
	if fingerprint != after {
		return projectindex.LocalListing{}, errors.New("project changed during listing")
	}
	return projectindex.LocalListing{DatabasePath: canonical, Project: project, Fingerprint: fingerprint}, nil
}

func readLocalStudioProject(path, remoteBaseURL, studioName string, user auth_service.User) (repository.ProjectInfo, error) {
	db, err := utils.OpenDbReadOnly(path)
	if err != nil {
		return repository.ProjectInfo{}, err
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return repository.ProjectInfo{}, err
	}
	defer tx.Rollback()
	if _, err = repository.GetUser(tx, user.Id); err != nil {
		return repository.ProjectInfo{}, err
	}
	projectID, err := utils.GetProjectId(tx)
	if err != nil {
		return repository.ProjectInfo{}, err
	}
	name, err := utils.GetProjectName(tx)
	if err != nil {
		return repository.ProjectInfo{}, err
	}
	version, err := utils.GetProjectVersion(tx)
	if err != nil {
		return repository.ProjectInfo{}, err
	}
	workingDir, err := utils.GetProjectWorkingDir(tx)
	if err != nil && version != migrations.LatestVersion {
		workingDir, err = utils.GetOldProjectWorkingDir(tx, user)
	}
	if err != nil {
		return repository.ProjectInfo{}, err
	}
	closed, err := utils.GetIsClosed(tx)
	if err != nil {
		return repository.ProjectInfo{}, err
	}
	previewID, err := repository.GetProjectPreviewHash(tx)
	if err != nil {
		return repository.ProjectInfo{}, err
	}
	icon, err := utils.GetProjectIcon(tx)
	if err != nil {
		return repository.ProjectInfo{}, err
	}
	syncToken, err := utils.GetProjectSyncToken(tx)
	if err != nil {
		return repository.ProjectInfo{}, err
	}
	remoteURL, _ := utils.GetRemoteUrl(tx)
	if studioName != "Personal" && !utils.IsValidURL(remoteURL) {
		remoteURL = strings.TrimRight(remoteBaseURL, "/") + "/" + name
	}
	hasRemote := utils.IsValidURL(remoteURL)
	// Older schemas are migrated when the project opens; some synced tables may not exist yet.
	unsynced := hasRemote && version != migrations.LatestVersion
	if version == migrations.LatestVersion {
		unsynced, err = HasUnsyncedChanges(tx)
		if err != nil {
			return repository.ProjectInfo{}, err
		}
	}
	if !hasRemote {
		remoteURL = path
	}
	ignoreList, err := repository.GetIgnoreList(tx)
	if err != nil {
		return repository.ProjectInfo{}, err
	}
	return repository.ProjectInfo{
		Id: projectID, Name: name, WorkingDirectory: workingDir, Uri: path,
		Remote: remoteURL, HasRemote: hasRemote, Version: version, Icon: icon, PreviewId: previewID,
		SyncToken: syncToken, IsUnsynced: unsynced, IsClosed: closed, Status: "normal",
		IsDownloaded: true, IsTracked: true, IsOffline: hasRemote, Valid: true, IgnoreList: ignoreList,
	}, nil
}

func untrackedPersonalProjects(projects []repository.ProjectInfo) ([]repository.ProjectInfo, error) {
	locations, err := settings.GetAllLocationPaths()
	if err != nil {
		return nil, err
	}
	tracked := make(map[string]bool, len(projects))
	for _, project := range projects {
		if project.IsDownloaded && project.IsTracked {
			tracked[project.Name] = true
			tracked[filepath.Base(project.WorkingDirectory)] = true
		}
	}
	untracked := []repository.ProjectInfo{}
	for _, location := range locations {
		items, err := GetUntrackedProjects(location.Path, tracked, location.ID)
		if err != nil {
			log.Printf("Failed to scan location %s: %v", location.Name, err)
			continue
		}
		untracked = append(untracked, items...)
	}
	return untracked, nil
}
