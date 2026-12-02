package integrations

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"clustta/internal/extensions"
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
		ID:          manifest.ID,
		Name:        manifest.Name,
		Description: manifest.Description,
		Icon:        icon,
		AuthType:    manifest.Authentication.Type,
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
	return extensions.ValidateToken(e.manifest.Extension, token, apiURL)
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

func (e *ExtensionClient) UploadPreview(token, apiURL, projectID, assetID, filePath, comment, taskStatusID string, onProgress UploadProgressFunc) error {
	params := map[string]string{
		"projectId":    projectID,
		"assetId":      assetID,
		"filePath":     filePath,
		"comment":      comment,
		"taskStatusId": taskStatusID,
	}
	progress := extensions.ProgressFunc(nil)
	if onProgress != nil {
		progress = extensions.ProgressFunc(onProgress)
	}
	return e.invoke("uploadPreview", token, apiURL, params, []string{filePath}, nil, progress)
}

func (e *ExtensionClient) GetExternalEntityURL(token, apiURL, projectID, entityID string) (string, error) {
	result := ""
	params := map[string]string{"apiUrl": apiURL, "projectId": projectID, "entityId": entityID}
	err := e.invoke("getExternalEntityURL", token, apiURL, params, nil, &result)
	return result, err
}

func (e *ExtensionClient) invoke(method, token, apiURL string, params any, allowedFiles []string, target any, progress ...extensions.ProgressFunc) error {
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
			AccessToken:  token,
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
