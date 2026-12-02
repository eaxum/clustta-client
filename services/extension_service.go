package services

import (
	"clustta/internal/extensions"
	"clustta/internal/integrations"
	"clustta/internal/settings"
	"fmt"
)

// ExtensionService manages user-installed .clx packages.
type ExtensionService struct{}

// GetExtensions lists installed extension versions selected by the local registry.
func (s *ExtensionService) GetExtensions() ([]extensions.InstalledExtension, error) {
	manager, err := extensionManager()
	if err != nil {
		return nil, err
	}
	return manager.List()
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
	client, err := integrations.NewExtensionClient(updated.Path)
	if err != nil {
		_ = manager.SetEnabled(extensionID, false)
		integrations.Unregister(extensionID)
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

func extensionManager() (*extensions.Manager, error) {
	root, err := settings.GetExtensionsPath()
	if err != nil {
		return nil, err
	}
	return extensions.NewManager(root)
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
