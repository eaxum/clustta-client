package services

import (
	"errors"
	"fmt"
	"os"

	"clustta/internal/constants"
	"clustta/internal/extensions"
	"clustta/internal/integrations"
	"clustta/internal/settings"
)

// ExtensionService manages user-installed .clx packages.
type ExtensionService struct{}

const (
	extensionHealthDisabled            = "disabled"
	extensionHealthHealthy             = "healthy"
	extensionHealthInvalid             = "invalid"
	extensionHealthNeedsAuthentication = "needs_authentication"
	extensionHealthUnavailable         = "unavailable"
)

// ExtensionHealth describes whether an installed extension is ready for use.
type ExtensionHealth struct {
	ExtensionID string `json:"extensionId"`
	Status      string `json:"status"`
}

// GetExtensions lists installed extension versions selected by the local registry.
func (s *ExtensionService) GetExtensions() ([]extensions.InstalledExtension, error) {
	manager, err := extensionManager()
	if err != nil {
		return nil, err
	}
	return manager.List()
}

// GetExtensionCatalog returns extensions from the remote catalog merged with local install state.
func (s *ExtensionService) GetExtensionCatalog(forceRefresh bool) (extensions.CatalogState, error) {
	root, manager, err := extensionRootAndManager()
	if err != nil {
		return extensions.CatalogState{}, err
	}
	installed, err := manager.List()
	if err != nil {
		return extensions.CatalogState{}, err
	}
	client := extensions.NewRegistryClient(root, constants.EXTENSION_REGISTRY_URL)
	return client.GetCatalog(installed, constants.VERSION, forceRefresh)
}

// InstallExtensionFromCatalog downloads, verifies, and installs an extension in a disabled state.
func (s *ExtensionService) InstallExtensionFromCatalog(extensionID, version string) (extensions.InstalledExtension, error) {
	return s.installFromCatalog(extensionID, version, false)
}

// UpdateExtensionFromCatalog downloads, verifies, and updates an installed extension.
func (s *ExtensionService) UpdateExtensionFromCatalog(extensionID, version string) (extensions.InstalledExtension, error) {
	updated, err := s.installFromCatalog(extensionID, version, true)
	if err != nil {
		return extensions.InstalledExtension{}, err
	}
	if !updated.Enabled {
		return updated, nil
	}
	return reloadEnabledExtension(updated)
}

func (s *ExtensionService) installFromCatalog(extensionID, version string, replace bool) (extensions.InstalledExtension, error) {
	root, manager, err := extensionRootAndManager()
	if err != nil {
		return extensions.InstalledExtension{}, err
	}
	client := extensions.NewRegistryClient(root, constants.EXTENSION_REGISTRY_URL)
	ver, err := client.FindVersion(extensionID, version)
	if err != nil {
		return extensions.InstalledExtension{}, err
	}
	if ver.Status == extensions.VersionStatusRevoked {
		return extensions.InstalledExtension{}, fmt.Errorf("extension %s %s is revoked", extensionID, version)
	}
	if !extensions.IsVersionCompatible(constants.VERSION, ver.MinimumClusttaVersion) {
		return extensions.InstalledExtension{}, fmt.Errorf("extension %s %s requires Clustta %s or newer", extensionID, version, ver.MinimumClusttaVersion)
	}
	tempPath, err := client.DownloadPackage(ver.DownloadURL, ver.PackageSHA256)
	if err != nil {
		return extensions.InstalledExtension{}, err
	}
	defer os.Remove(tempPath)

	return manager.InstallVerified(tempPath, extensionID, ver.PackageSHA256, ver.ContentSHA256, replace)
}

// GetExtensionHealth validates an enabled extension and its stored credentials.
func (s *ExtensionService) GetExtensionHealth(extensionID string) (ExtensionHealth, error) {
	manager, err := extensionManager()
	if err != nil {
		return ExtensionHealth{}, err
	}
	installed, err := findInstalledExtension(manager, extensionID)
	if err != nil {
		return ExtensionHealth{}, err
	}
	health := ExtensionHealth{ExtensionID: extensionID}
	if installed.ValidationError != "" {
		health.Status = extensionHealthInvalid
		return health, nil
	}
	if !installed.Enabled {
		health.Status = extensionHealthDisabled
		return health, nil
	}
	if installed.Manifest.Authentication.Type == "none" {
		health.Status = extensionHealthHealthy
		return health, nil
	}
	integration, err := integrations.Get(extensionID)
	if err != nil {
		health.Status = extensionHealthUnavailable
		return health, nil
	}
	credential, err := settings.GetIntegrationCredential(extensionID)
	if err != nil || credential.AccessToken == "" {
		health.Status = extensionHealthNeedsAuthentication
		return health, nil
	}
	valid, err := integration.ValidateToken(credential.AccessToken, credential.ApiUrl)
	if err != nil {
		health.Status = extensionHealthUnavailable
		return health, nil
	}
	if !valid {
		health.Status = extensionHealthNeedsAuthentication
		return health, nil
	}
	health.Status = extensionHealthHealthy
	return health, nil
}

// InstallExtension validates and installs a local .clx package in a disabled state.
func (s *ExtensionService) InstallExtension(packagePath string) (extensions.InstalledExtension, error) {
	manager, err := extensionManager()
	if err != nil {
		return extensions.InstalledExtension{}, err
	}
	return manager.Install(packagePath)
}

// UpdateExtension installs a newer version or safely replaces the active package.
func (s *ExtensionService) UpdateExtension(extensionID, packagePath string) (extensions.InstalledExtension, error) {
	manager, err := extensionManager()
	if err != nil {
		return extensions.InstalledExtension{}, err
	}
	updated, err := manager.InstallOrReplace(packagePath, extensionID)
	if err != nil {
		return extensions.InstalledExtension{}, err
	}
	if !updated.Enabled {
		return updated, nil
	}
	return reloadEnabledExtension(updated)
}

func reloadEnabledExtension(updated extensions.InstalledExtension) (extensions.InstalledExtension, error) {
	manager, err := extensionManager()
	if err != nil {
		return extensions.InstalledExtension{}, err
	}
	client, err := integrations.NewExtensionClient(updated.Path)
	if err != nil {
		_ = manager.SetEnabled(updated.Manifest.ID, false)
		integrations.Unregister(updated.Manifest.ID)
		return extensions.InstalledExtension{}, err
	}
	integrations.Register(client)
	return updated, nil
}

// SetExtensionEnabled enables or disables an installed extension.
func (s *ExtensionService) SetExtensionEnabled(extensionID string, enabled bool) error {
	manager, err := extensionManager()
	if err != nil {
		return err
	}
	if !enabled {
		if err := manager.SetEnabled(extensionID, false); err != nil {
			return err
		}
		integrations.Unregister(extensionID)
		return nil
	}
	extension, err := findInstalledExtension(manager, extensionID)
	if err != nil {
		return err
	}
	if extension.ValidationError != "" {
		return errors.New(extension.ValidationError)
	}
	client, err := integrations.NewExtensionClient(extension.Path)
	if err != nil {
		return err
	}
	if err := manager.SetEnabled(extensionID, true); err != nil {
		return err
	}
	integrations.Register(client)
	return nil
}

// SetExtensionVersion selects an installed rollback or update version.
func (s *ExtensionService) SetExtensionVersion(extensionID, version string) error {
	manager, err := extensionManager()
	if err != nil {
		return err
	}
	return manager.SetActiveVersion(extensionID, version)
}

// UninstallExtension disables, unregisters, and removes an extension.
func (s *ExtensionService) UninstallExtension(extensionID string) error {
	manager, err := extensionManager()
	if err != nil {
		return err
	}
	if err := manager.SetEnabled(extensionID, false); err != nil {
		return err
	}
	integrations.Unregister(extensionID)
	return manager.Uninstall(extensionID)
}

func extensionRootAndManager() (string, *extensions.Manager, error) {
	root, err := settings.GetExtensionsPath()
	if err != nil {
		return "", nil, err
	}
	manager, err := extensions.NewManager(root)
	if err != nil {
		return "", nil, err
	}
	return root, manager, nil
}

func extensionManager() (*extensions.Manager, error) {
	_, manager, err := extensionRootAndManager()
	return manager, err
}

func findInstalledExtension(manager *extensions.Manager, extensionID string) (extensions.InstalledExtension, error) {
	installed, err := manager.List()
	if err != nil {
		return extensions.InstalledExtension{}, err
	}
	for _, extension := range installed {
		if extension.Manifest.ID == extensionID {
			return extension, nil
		}
	}
	return extensions.InstalledExtension{}, fmt.Errorf("extension not installed: %s", extensionID)
}
