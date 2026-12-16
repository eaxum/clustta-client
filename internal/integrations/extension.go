package integrations

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"clustta/internal/extensions"
	"clustta/internal/settings"
)

type extensionInvoker interface {
	Invoke(request extensions.HostRequest, onProgress extensions.ProgressFunc) (json.RawMessage, error)
}

// ExtensionClient adapts an installed .clx package to the existing integration contract.
type ExtensionClient struct {
	manifest ManifestAdapter
	path     string
	invoker  extensionInvoker
}

// ManifestAdapter contains the extension fields needed by the integration registry.
type ManifestAdapter struct {
	Extension extensions.Manifest
}

// NewExtensionClient loads an installed extension through the process host.
func NewExtensionClient(extensionPath string) (*ExtensionClient, error) {
	manifestData, err := os.ReadFile(filepath.Join(extensionPath, "manifest.json"))
	if err != nil {
		return nil, err
	}
	manifest, err := extensions.ParseManifest(manifestData)
	if err != nil {
		return nil, err
	}
	invoker, err := extensions.NewProcessInvoker()
	if err != nil {
		return nil, err
	}
	return newExtensionClient(extensionPath, manifest, invoker), nil
}

func newExtensionClient(extensionPath string, manifest extensions.Manifest, invoker extensionInvoker) *ExtensionClient {
	return &ExtensionClient{
		manifest: ManifestAdapter{Extension: manifest},
		path:     extensionPath,
		invoker:  invoker,
	}
}

func (e *ExtensionClient) ID() string {
	return e.manifest.Extension.ID
}

func (e *ExtensionClient) Name() string {
	return e.manifest.Extension.Name
}

func (e *ExtensionClient) GetInfo() IntegrationInfo {
	manifest := e.manifest.Extension
	icon := extensions.ResolveIcon(e.path, manifest)
	if icon == "" {
		icon = "brick"
	}
	return IntegrationInfo{
		ID:                manifest.ID,
		Name:              manifest.Name,
		Description:       manifest.Description,
		Icon:              icon,
		AuthType:          manifest.Authentication.Type,
		APIURL:            manifest.Authentication.APIURL,
		DevelopmentAPIURL: manifest.Authentication.DevelopmentAPIURL,
		Mapping:           manifest.Mapping,
	}
}

func (e *ExtensionClient) Authenticate(credentials map[string]string) (AuthResult, error) {
	session, err := extensions.Authenticate(e.manifest.Extension, credentials)
	return AuthResult{
		Success:      session.Success,
		UserID:       session.UserID,
		UserName:     session.UserName,
		UserEmail:    session.UserEmail,
		AccessToken:  session.AccessToken,
		RefreshToken: session.RefreshToken,
		ExpiresAt:    session.ExpiresAt,
		Error:        session.Error,
	}, err
}

func (e *ExtensionClient) ValidateToken(token, apiURL string) (bool, error) {
	activeToken, err := e.activeToken(token)
	if err != nil {
		return false, err
	}
	return extensions.ValidateToken(e.manifest.Extension, activeToken, apiURL)
}

func (e *ExtensionClient) GetProjects(token, apiURL string) ([]ExternalProject, error) {
	result := []ExternalProject{}
	err := e.invoke("getProjects", token, apiURL, nil, nil, &result)
	return result, err
}

func (e *ExtensionClient) GetProjectCollections(token, apiURL, projectID string) ([]ExternalCollection, error) {
	result := []ExternalCollection{}
	err := e.invoke("getProjectCollections", token, apiURL, map[string]string{"projectId": projectID}, nil, &result)
	return result, err
}

func (e *ExtensionClient) GetProjectAssets(token, apiURL, projectID string) ([]ExternalAsset, error) {
	result := []ExternalAsset{}
	err := e.invoke("getProjectAssets", token, apiURL, map[string]string{"projectId": projectID}, nil, &result)
	return result, err
}

func (e *ExtensionClient) GetCollectionTypes(token, apiURL, projectID string) ([]ExternalTypeInfo, error) {
	result := []ExternalTypeInfo{}
	err := e.invoke("getCollectionTypes", token, apiURL, map[string]string{"projectId": projectID}, nil, &result)
	return result, err
}

func (e *ExtensionClient) GetAssetTypes(token, apiURL, projectID string) ([]ExternalTypeInfo, error) {
	result := []ExternalTypeInfo{}
	err := e.invoke("getAssetTypes", token, apiURL, map[string]string{"projectId": projectID}, nil, &result)
	return result, err
}

func (e *ExtensionClient) GetTaskStatuses(token, apiURL, projectID string) ([]ExternalStatusInfo, error) {
	result := []ExternalStatusInfo{}
	err := e.invoke("getTaskStatuses", token, apiURL, map[string]string{"projectId": projectID}, nil, &result)
	return result, err
}

func (e *ExtensionClient) UpdateAssetStatus(token, apiURL, projectID, assetID, status string) error {
	params := map[string]string{"projectId": projectID, "assetId": assetID, "status": status}
	return e.invoke("updateAssetStatus", token, apiURL, params, nil, nil)
}

func (e *ExtensionClient) UploadPreview(token, apiURL, projectID, assetID, checkpointID string, checkpointVersion int64, filePath, comment, taskStatusID string, onProgress UploadProgressFunc) error {
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return err
	}
	params := map[string]any{
		"projectId":    projectID,
		"assetId":      assetID,
		"checkpointId": checkpointID,
		"filePath":     filePath,
		"fileSize":     fileInfo.Size(),
		"comment":      comment,
		"taskStatusId": taskStatusID,
	}
	if checkpointVersion > 0 {
		params["checkpointVersion"] = checkpointVersion
	}
	progress := extensions.ProgressFunc(nil)
	if onProgress != nil {
		progress = extensions.ProgressFunc(onProgress)
	}
	return e.invoke("uploadPreview", token, apiURL, params, []string{filePath}, nil, progress)
}

func (e *ExtensionClient) GetExternalEntityURL(token, apiURL, projectID, entityID, parentID, parentType string) (string, error) {
	result := ""
	params := map[string]string{
		"apiUrl":     apiURL,
		"projectId":  projectID,
		"entityId":   entityID,
		"parentId":   parentID,
		"parentType": parentType,
	}
	err := e.invoke("getExternalEntityURL", token, apiURL, params, nil, &result)
	return result, err
}

func (e *ExtensionClient) invoke(method, token, apiURL string, params any, allowedFiles []string, target any, progress ...extensions.ProgressFunc) error {
	activeToken, err := e.activeToken(token)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(params)
	if err != nil {
		return err
	}
	auth := e.manifest.Extension.Authentication
	request := extensions.HostRequest{
		ExtensionPath: e.path,
		Method:        method,
		Params:        encoded,
		Broker: extensions.BrokerConfig{
			APIURL:       strings.TrimRight(apiURL, "/"),
			AccessToken:  activeToken,
			Header:       auth.Header,
			Scheme:       auth.Scheme,
			AllowedFiles: allowedFiles,
		},
	}
	var onProgress extensions.ProgressFunc
	if len(progress) > 0 {
		onProgress = progress[0]
	}
	result, err := e.invoker.Invoke(request, onProgress)
	if err != nil {
		return err
	}
	if target == nil || len(result) == 0 || string(result) == "null" {
		return nil
	}
	if err := json.Unmarshal(result, target); err != nil {
		return fmt.Errorf("decode %s extension result: %w", method, err)
	}
	return nil
}

func (e *ExtensionClient) activeToken(fallback string) (string, error) {
	credential, err := settings.GetIntegrationCredential(e.ID())
	if err != nil || credential.AccessToken == "" {
		return fallback, nil
	}
	if e.manifest.Extension.Authentication.Type != "oidc" || credential.RefreshToken == "" {
		return credential.AccessToken, nil
	}
	if credential.ExpiresAt == 0 || time.Now().Unix() < credential.ExpiresAt-60 {
		return credential.AccessToken, nil
	}
	manifest := e.manifest.Extension
	if strings.EqualFold(
		strings.TrimRight(credential.ApiUrl, "/"),
		strings.TrimRight(manifest.Authentication.DevelopmentAPIURL, "/"),
	) {
		manifest.Authentication.APIURL = manifest.Authentication.DevelopmentAPIURL
		manifest.Authentication.Issuer = manifest.Authentication.DevelopmentIssuer
		if manifest.Authentication.DevelopmentResource != "" {
			manifest.Authentication.Resource = manifest.Authentication.DevelopmentResource
		}
	}
	session, err := extensions.RefreshOIDC(manifest, credential.RefreshToken)
	if err != nil {
		return "", err
	}
	credential.AccessToken = session.AccessToken
	credential.RefreshToken = session.RefreshToken
	credential.ExpiresAt = session.ExpiresAt
	credential.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := settings.SaveIntegrationCredential(credential); err != nil {
		return "", err
	}
	return credential.AccessToken, nil
}
