package services

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"clustta/internal/auth_service"
	"clustta/internal/constants"
	projectindex "clustta/internal/project_index"
	"clustta/internal/repository"
	"clustta/internal/repository/sync_service"
	"clustta/internal/settings"
	"clustta/internal/transfer"
	"github.com/google/uuid"
)

const PersonalStudioID = "personal"

type ProjectCreationOptions struct {
	Name        string `json:"name"`
	LocationID  string `json:"location_id,omitempty"`
	StorageMode string `json:"storage_mode,omitempty"`
}

func validComponent(value string) bool {
	return filepath.IsLocal(value) && strings.TrimSpace(value) == value && !strings.HasSuffix(value, ".") && !strings.ContainsAny(value, `/\<>:"|?*#%`) && strings.IndexFunc(value, unicode.IsControl) < 0
}

func creationStudio(id string) (settings.Studio, error) {
	studios, err := projectindex.ListStudios(false)
	if err != nil {
		return settings.Studio{}, err
	}
	for _, s := range studios {
		personal := s.Name == "Personal" && s.Id == ""
		if (personal && id == PersonalStudioID) || (id != "" && s.Id == id) {
			if s.HostingMode == "shared_personal" || !validComponent(s.Name) {
				return settings.Studio{}, errors.New("cannot create projects in this studio")
			}
			return s, nil
		}
	}
	return settings.Studio{}, errors.New("studio ID not found for this account")
}

func creationLocation(id string) (settings.ProjectLocation, error) {
	if id == "" {
		return settings.GetDefaultLocation()
	}
	locations, err := settings.GetAllLocationPaths()
	if err != nil {
		return settings.ProjectLocation{}, err
	}
	for _, loc := range locations {
		if loc.ID == id {
			return loc, nil
		}
	}
	return settings.ProjectLocation{}, errors.New("project location not found")
}

// CreateAndPrepareProject creates a project using the desktop's selected location and folder.
func (p *ProjectService) CreateAndPrepareProject(ctx context.Context, studioID, key string, options ProjectCreationOptions, existingFolder bool, template string) (repository.ProjectInfo, error) {
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return repository.ProjectInfo{}, err
	}
	return PrepareStudioProject(ctx, user.Id, studioID, key, options, existingFolder, template, func(string, int) {})
}

func PrepareStudioProject(ctx context.Context, accountID, studioID, key string, options ProjectCreationOptions, existingFolder bool, template string, progress func(string, int)) (repository.ProjectInfo, error) {
	var empty repository.ProjectInfo
	if key == "" || !validComponent(options.Name) || (template != "" && !validComponent(template)) {
		return empty, errors.New("a request key and valid project and template names are required")
	}
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return empty, err
	}
	if user.Id != accountID {
		return empty, errors.New("active account changed")
	}
	studio, err := creationStudio(studioID)
	if err != nil {
		return empty, err
	}
	loc, err := creationLocation(options.LocationID)
	if err != nil {
		return empty, err
	}
	db, work, remote, err := creationPaths(studio, loc, options, existingFolder)
	if err != nil {
		return empty, err
	}
	dir := filepath.Dir(db)
	release, err := transfer.Exclusive(db)
	if err != nil {
		return empty, err
	}
	defer release()
	releaseDest, err := transfer.ReserveDestination(db, work)
	if err != nil {
		return empty, err
	}
	defer releaseDest()
	expectedID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(strings.Join([]string{accountID, studioID, key, options.Name}, "\x00"))).String()
	receipt := filepath.Join(dir, ".creation-"+expectedID)
	projectID := expectedID
	if data, readErr := os.ReadFile(receipt); readErr == nil {
		if _, parseErr := uuid.Parse(string(data)); parseErr != nil {
			return empty, fmt.Errorf("invalid project creation receipt: %w", parseErr)
		}
		projectID = string(data)
	} else if !os.IsNotExist(readErr) {
		return empty, readErr
	}
	if err = ctx.Err(); err != nil {
		return empty, err
	}
	if _, err = os.Lstat(db); err == nil {
		info, e := repository.GetProjectInfo(db, user)
		if e != nil || info.Id != projectID {
			return empty, errors.New("a different project already occupies the database path")
		}
		if info.WorkingDirectory != work {
			return empty, errors.New("project already prepared at a different location")
		}
	} else if !os.IsNotExist(err) {
		return empty, err
	} else {
		if err = os.MkdirAll(dir, 0755); err != nil {
			return empty, err
		}
		stage, err := os.MkdirTemp(dir, ".prepare-")
		if err != nil {
			return empty, err
		}
		defer os.RemoveAll(stage)
		stagedDB := filepath.Join(stage, filepath.Base(db))
		releaseSearch := projectindex.BeginSearchSourceMutation(db)
		defer releaseSearch()
		if remote != "" {
			progress("Creating studio project", 5)
			if projectID == expectedID {
				info, createErr := repository.CreateProjectWithStorageMode(remote, studio.Name, work, "", expectedID, options.StorageMode, user)
				if createErr != nil {
					info, err = repository.GetProjectInfo(remote, user)
					if err != nil || info.Id != expectedID {
						return empty, createErr
					}
				}
				if info.Id != expectedID {
					// Self-hosted studios choose their own ID. Retain it for retry after a failed clone.
					if _, err = uuid.Parse(info.Id); err != nil {
						return empty, errors.New("studio returned an invalid project ID")
					}
					projectID = info.Id
					if err = os.WriteFile(receipt, []byte(projectID), 0600); err != nil {
						return empty, fmt.Errorf("studio created project %s: %w", projectID, err)
					}
				}
			}
			progress("Preparing local workspace", 20)
			syncOptions := sync_service.SyncOptions{OnlyLatestCheckpoints: true, AssetDependencies: true, Templates: true}
			err = sync_service.CloneProject(ctx, remote, stagedDB, studio.Name, work, user, syncOptions, func(current, total int, message, _ string) {
				if total > 0 {
					progress(message, 20+70*min(current, total)/total)
				}
			})
		} else {
			_, err = repository.CreateProject(stagedDB, studio.Name, work, template, expectedID, user)
		}
		if err != nil {
			return empty, fmt.Errorf("prepare project %s: %w", projectID, err)
		}
		prepared, err := repository.GetProjectInfo(stagedDB, user)
		if err != nil {
			return empty, err
		}
		if prepared.Id != projectID {
			return empty, errors.New("studio project identity changed during preparation")
		}
		if err = ctx.Err(); err != nil {
			return empty, err
		}
		if err = os.MkdirAll(work, 0755); err != nil {
			return empty, err
		}
		// Publish the closed database without replacing a concurrently created project.
		if err = os.Link(stagedDB, db); err != nil {
			return empty, fmt.Errorf("publish prepared database: %w", err)
		}
	}
	info, err := repository.GetProjectInfo(db, user)
	if err != nil {
		return empty, err
	}
	if err = settings.AssignProjectToLocation(info.Id, loc.ID); err != nil {
		return empty, err
	}
	entry := projectindex.Entry{ProjectID: info.Id, ProjectName: info.Name, StudioName: studio.Name, DatabasePath: db, WorkingDirectory: work}
	if err = projectindex.UpsertManyForAccount(accountID, []projectindex.Entry{entry}); err != nil {
		return empty, err
	}
	info.IsDownloaded = true
	info.IsTracked = true
	info.LocationID = loc.ID
	return info, nil
}

func creationPaths(studio settings.Studio, loc settings.ProjectLocation, options ProjectCreationOptions, existingFolder bool) (string, string, string, error) {
	personal := studio.Name == "Personal" && studio.Id == ""
	root, err := transfer.CanonicalProject(loc.Path)
	if err != nil {
		return "", "", "", err
	}
	work := filepath.Join(root, options.Name)
	if !personal && !existingFolder {
		work = filepath.Join(root, studio.Name, options.Name)
	}
	work, err = transfer.CanonicalProject(work)
	if err != nil {
		return "", "", "", err
	}
	rel, err := filepath.Rel(root, work)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return "", "", "", errors.New("workspace escapes configured location")
	}
	var dir, remote string
	if personal {
		dir, err = settings.GetProjectDirectory()
	} else {
		dir, err = settings.GetSharedProjectDirectory()
		dir = filepath.Join(dir, studio.Name)
		if err == nil {
			base := studio.Url
			if studio.HostingMode == "cloud" {
				base = constants.HOST + "/studio/" + url.PathEscape(studio.Id)
			} else if studio.AltUrl != "" {
				base, err = (&StudioService{}).ResolveStudioUrl(base, studio.AltUrl)
			}
			u, e := url.Parse(base)
			if e != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
				return "", "", "", errors.New("studio has no valid server URL")
			}
			remote = u.JoinPath(options.Name).String()
		}
	}
	if err != nil {
		return "", "", "", err
	}
	return filepath.Join(dir, options.Name+".clst"), work, remote, nil
}
