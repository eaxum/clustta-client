package services

import (
	"log"
	"path"
	"path/filepath"
	"strings"

	"clustta/internal/auth_service"
	"clustta/internal/project_index"
	"clustta/internal/repository"
	"clustta/internal/settings"
	"clustta/internal/utils"
)

func registerProjectInIndex(project repository.ProjectInfo, studioName, accountID string) {
	if utils.IsValidURL(project.Uri) || strings.TrimSpace(project.WorkingDirectory) == "" {
		return
	}
	entry := projectindex.Entry{
		ProjectID: project.Id, ProjectName: project.Name, StudioName: studioName,
		DatabasePath: project.Uri, WorkingDirectory: project.WorkingDirectory,
	}
	if err := projectindex.UpsertManyForAccount(accountID, []projectindex.Entry{entry}); err != nil {
		log.Printf("Failed to update project index for %s: %v", studioName, err)
	}
}

func registerLocalProjectPath(projectPath, studioName string, user auth_service.User) {
	project, err := repository.GetProjectInfo(projectPath, user)
	if err != nil {
		log.Printf("Failed to index project %s: %v", projectPath, err)
		return
	}
	registerProjectInIndex(project, studioName, user.Id)
}

func localProjectDatabasePath(projectURI, studioName string) (string, error) {
	if !utils.IsValidURL(projectURI) {
		return projectURI, nil
	}
	projectDirectory, err := settings.GetSharedProjectDirectory()
	if studioName == "Personal" {
		projectDirectory, err = settings.GetProjectDirectory()
	}
	if err != nil {
		return "", err
	}
	if studioName != "Personal" {
		projectDirectory = filepath.Join(projectDirectory, studioName)
	}
	return filepath.Join(projectDirectory, path.Base(projectURI)+".clst"), nil
}
