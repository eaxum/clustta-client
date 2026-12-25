package services

import (
	"clustta/internal/server/models"
	"clustta/internal/studio_service"
	"strings"
)

type StudioService struct{}

// Fetches all users associated with a studio by studio ID
func (s *StudioService) GetStudioUsers(studioId string) ([]models.StudioUserInfo, error) {
	users, err := studio_service.GetStudioUsers(studioId)
	if err != nil {
		return users, err
	}
	return users, nil
}

// Adds a new collaborator to a studio with specified role
func (s *StudioService) AddCollaborator(email, studioId, roleName string) (interface{}, error) {
	// Convert role name to lowercase to match JS version
	roleName = strings.ToLower(roleName)

	result, err := studio_service.AddCollaborator(email, studioId, roleName)
	if err != nil {
		return result, err
	}
	return result, nil
}

// Changes the role of an existing collaborator in a studio
func (s *StudioService) ChangeCollaboratorRole(userId, studioId, roleName string) (interface{}, error) {
	// Convert role name to lowercase to match JS version
	roleName = strings.ToLower(roleName)

	result, err := studio_service.ChangeCollaboratorRole(userId, studioId, roleName)
	if err != nil {
		return result, err
	}
	return result, nil
}

// Removes a collaborator from a studio by user ID
func (s *StudioService) RemoveCollaborator(userId, studioId string) (interface{}, error) {
	result, err := studio_service.RemoveCollaborator(userId, studioId)
	if err != nil {
		return result, err
	}
	return result, nil
}

// Checks if a studio server is online or offline by URL
func (s *StudioService) GetStudioStatus(studioUrl string) (string, error) {
	status, err := studio_service.GetStudioStatus(studioUrl)
	if err != nil {
		return "offline", err
	}
	return status, nil
}

// Gets the version of a studio server
func (s *StudioService) GetServerVersion(studioUrl string) (string, error) {
	version, err := studio_service.GetServerVersion(studioUrl)
	if err != nil {
		return "", err
	}
	return version, nil
}

// Gets VM-local project and storage usage from a private studio server.
func (s *StudioService) GetStudioUsage(studioUrl string) (studio_service.StudioUsage, error) {
	usage, err := studio_service.GetStudioUsage(studioUrl)
	if err != nil {
		return studio_service.StudioUsage{}, err
	}
	return usage, nil
}

func (s *StudioService) GetStorageConversions(studioUrl string) ([]studio_service.StorageConversionState, error) {
	return studio_service.GetStorageConversions(studioUrl)
}

func (s *StudioService) StartStorageConversion(studioUrl, projectName, targetMode, _ string) (studio_service.StorageConversionState, error) {
	return studio_service.StartStorageConversion(studioUrl, projectName, targetMode)
}

// Registers a new studio with name, URL, and hosting mode.
func (s *StudioService) RegisterStudio(name, studioUrl, hostingMode string) (interface{}, error) {
	result, err := studio_service.RegisterStudio(name, studioUrl, hostingMode)
	if err != nil {
		return result, err
	}
	return result, nil
}

// Updates studio configuration including URLs, port, and key
func (s *StudioService) UpdateStudio(studioName, url, altUrl, port, key string) (interface{}, error) {
	result, err := studio_service.UpdateStudio(studioName, url, altUrl, port, key)
	if err != nil {
		return result, err
	}
	return result, nil
}

// Updates a private (self-hosted) studio's local config via PUT /studio-info on the
// studio server itself. Pass "" for any field that should be left unchanged.
func (s *StudioService) UpdateStudioInfo(studioUrl, name, url, altUrl, port string) (studio_service.StudioInfo, error) {
	return studio_service.UpdateStudioInfo(studioUrl, name, url, altUrl, port)
}

// Verifies a deployment code for studio access
func (s *StudioService) VerifyDeploymentCode(code string) (bool, string, error) {
	valid, message, err := studio_service.VerifyDeploymentCode(code)
	if err != nil {
		return false, "", err
	}
	return valid, message, nil
}

// Races the primary and alternative studio URLs, returning whichever responds first.
// Falls back to the primary URL if no alternative is set.
func (s *StudioService) ResolveStudioUrl(url, altUrl string) (string, error) {
	resolvedUrl, err := studio_service.ResolveStudioUrl(url, altUrl)
	if err != nil {
		return resolvedUrl, err
	}
	return resolvedUrl, nil
}

// Checks if a studio name is already registered
func (s *StudioService) CheckStudioNameExists(studioName string) (bool, error) {
	exists, err := studio_service.CheckStudioNameExists(studioName)
	if err != nil {
		return false, err
	}
	return exists, nil
}

// StudioInfo type alias for frontend bindings
type StudioInfo = studio_service.StudioInfo

// GetStudioInfo fetches studio metadata from a private studio server.
// Used when authenticated against a private server to discover its details.
func (s *StudioService) GetStudioInfo(studioUrl string) (studio_service.StudioInfo, error) {
	info, err := studio_service.GetStudioInfo(studioUrl)
	if err != nil {
		return studio_service.StudioInfo{}, err
	}
	return info, nil
}

func (s *StudioService) GetStudioAuthentication(studioURL string) (studio_service.StudioAuthentication, error) {
	return studio_service.GetStudioAuthentication(studioURL)
}

func (s *StudioService) SaveStudioAuthenticationPolicy(studioURL string, policy studio_service.AuthenticationPolicy) (studio_service.AuthenticationPolicy, error) {
	return studio_service.SaveStudioAuthenticationPolicy(studioURL, policy)
}

func (s *StudioService) SaveStudioAuthenticationProvider(studioURL string, provider studio_service.AuthenticationProviderConfig) (studio_service.AuthenticationProviderConfig, error) {
	return studio_service.SaveStudioAuthenticationProvider(studioURL, provider)
}

func (s *StudioService) DeleteStudioAuthenticationProvider(studioURL, providerID string) error {
	return studio_service.DeleteStudioAuthenticationProvider(studioURL, providerID)
}

func (s *StudioService) TestStudioAuthenticationProvider(studioURL, providerID string) error {
	return studio_service.TestStudioAuthenticationProvider(studioURL, providerID)
}

func (s *StudioService) ListStudioInvitations(studioURL string) ([]studio_service.StudioInvitation, error) {
	return studio_service.ListStudioInvitations(studioURL)
}

func (s *StudioService) ResendStudioInvitation(studioURL, inviteID string) (studio_service.StudioInvitationActionResult, error) {
	return studio_service.ResendStudioInvitation(studioURL, inviteID)
}

func (s *StudioService) RevokeStudioInvitation(studioURL, inviteID string) error {
	return studio_service.RevokeStudioInvitation(studioURL, inviteID)
}

func (s *StudioService) AdminResetUserPassword(studioURL, userID string) (studio_service.StudioPasswordResetResult, error) {
	return studio_service.AdminResetUserPassword(studioURL, userID)
}

func (s *StudioService) GetStudioMail(studioURL string) (studio_service.StudioMailConfig, error) {
	return studio_service.GetStudioMail(studioURL)
}

func (s *StudioService) SaveStudioMail(studioURL string, cfg studio_service.StudioMailConfig) (studio_service.StudioMailConfig, error) {
	return studio_service.SaveStudioMail(studioURL, cfg)
}

func (s *StudioService) TestStudioMail(studioURL, to string) error {
	return studio_service.TestStudioMail(studioURL, to)
}

func (s *StudioService) GetStudioLogo(studioId, studioUrl, hostingMode string, logoMTime int64) (string, error) {
	return studio_service.GetStudioLogo(studioId, studioUrl, hostingMode, logoMTime)
}

func (s *StudioService) UploadStudioLogo(studioId, studioUrl, hostingMode, filePath string) (studio_service.StudioLogoMeta, error) {
	return studio_service.UploadStudioLogo(studioId, studioUrl, hostingMode, filePath)
}

func (s *StudioService) DeleteStudioLogo(studioId, studioUrl, hostingMode string) (studio_service.StudioLogoMeta, error) {
	return studio_service.DeleteStudioLogo(studioId, studioUrl, hostingMode)
}
