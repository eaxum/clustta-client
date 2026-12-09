package extensions

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	manifestFileName       = "manifest.json"
	registryFileName       = "registry.json"
	maxExtensionFiles      = 256
	maxExtensionFileSize   = 16 << 20
	maxExtensionTotalSize  = 64 << 20
	registryFilePermission = 0o600
)

// InstalledExtension describes a package known to the local extension manager.
type InstalledExtension struct {
	Manifest        Manifest `json:"manifest"`
	Path            string   `json:"path"`
	Icon            string   `json:"icon,omitempty"`
	Enabled         bool     `json:"enabled"`
	Verified        bool     `json:"verified"`
	Revoked         bool     `json:"revoked,omitempty"`
	RevokeReason    string   `json:"revokeReason,omitempty"`
	InstalledAt     string   `json:"installedAt"`
	ValidationError string   `json:"validationError,omitempty"`
}

type registry struct {
	Extensions map[string]registryEntry `json:"extensions"`
}

type registryEntry struct {
	Version     string `json:"version"`
	Enabled     bool   `json:"enabled"`
	InstalledAt string `json:"installedAt"`
}

// Manager installs and tracks extension packages under one application directory.
type Manager struct {
	root       string
	trustRoots []TrustRoot
}

// NewManager creates an extension manager rooted at an explicit directory.
func NewManager(root string) (*Manager, error) {
	root = filepath.Clean(strings.TrimSpace(root))
	if root == "" || root == "." {
		return nil, errors.New("extension root is required")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("create extension root: %w", err)
	}
	return &Manager{root: root, trustRoots: OfficialTrustRoots()}, nil
}

// Install validates and extracts a .clx package without replacing older versions.
func (m *Manager) Install(packagePath string) (InstalledExtension, error) {
	return m.install(packagePath, "", "", "", false)
}

// InstallOrReplace installs an update or safely replaces the same version.
func (m *Manager) InstallOrReplace(packagePath, expectedExtensionID string) (InstalledExtension, error) {
	if !extensionIDPattern.MatchString(expectedExtensionID) {
		return InstalledExtension{}, errors.New("invalid extension id")
	}
	return m.install(packagePath, expectedExtensionID, "", "", true)
}

// InstallVerified validates archive and content SHA-256 digests before activating a package.
func (m *Manager) InstallVerified(
	packagePath string,
	expectedExtensionID string,
	expectedPackageSHA256 string,
	expectedContentSHA256 string,
	replace bool,
) (InstalledExtension, error) {
	if !extensionIDPattern.MatchString(expectedExtensionID) {
		return InstalledExtension{}, errors.New("invalid extension id")
	}
	return m.install(packagePath, expectedExtensionID, expectedPackageSHA256, expectedContentSHA256, replace)
}

func (m *Manager) install(
	packagePath string,
	expectedExtensionID string,
	expectedPackageSHA256 string,
	expectedContentSHA256 string,
	replace bool,
) (InstalledExtension, error) {
	if strings.ToLower(filepath.Ext(packagePath)) != ".clx" {
		return InstalledExtension{}, errors.New("extension package must use the .clx suffix")
	}
	if expectedPackageSHA256 != "" {
		actualPackageSHA256, err := FileSHA256(packagePath)
		if err != nil {
			return InstalledExtension{}, fmt.Errorf("hash extension package: %w", err)
		}
		if !strings.EqualFold(actualPackageSHA256, strings.TrimSpace(expectedPackageSHA256)) {
			return InstalledExtension{}, errors.New("extension package SHA-256 digest does not match expected value")
		}
	}
	archive, err := zip.OpenReader(packagePath)
	if err != nil {
		return InstalledExtension{}, fmt.Errorf("open extension package: %w", err)
	}
	defer archive.Close()

	manifest, err := readArchiveManifest(archive.File)
	if err != nil {
		return InstalledExtension{}, err
	}
	if expectedExtensionID != "" && manifest.ID != expectedExtensionID {
		return InstalledExtension{}, fmt.Errorf("package contains extension %s, expected %s", manifest.ID, expectedExtensionID)
	}
	target := filepath.Join(m.root, manifest.ID, manifest.Version)
	targetExists := false
	if _, err := os.Stat(target); err == nil {
		targetExists = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return InstalledExtension{}, err
	}
	if targetExists && !replace {
		return InstalledExtension{}, fmt.Errorf("extension %s %s is already installed", manifest.ID, manifest.Version)
	}

	tempRoot, err := os.MkdirTemp(m.root, ".install-*")
	if err != nil {
		return InstalledExtension{}, err
	}
	defer os.RemoveAll(tempRoot)
	if err := extractArchive(archive.File, tempRoot); err != nil {
		return InstalledExtension{}, err
	}
	if expectedContentSHA256 != "" {
		actualContentSHA256, err := ContentSHA256(tempRoot)
		if err != nil {
			return InstalledExtension{}, fmt.Errorf("hash extracted extension content: %w", err)
		}
		if !strings.EqualFold(actualContentSHA256, strings.TrimSpace(expectedContentSHA256)) {
			return InstalledExtension{}, errors.New("extracted extension content SHA-256 digest does not match expected value")
		}
	}
	if _, err := os.Stat(filepath.Join(tempRoot, filepath.FromSlash(manifest.Entrypoint))); err != nil {
		return InstalledExtension{}, errors.New("extension entrypoint is missing from package")
	}
	if isPackageIcon(manifest.Icon) {
		iconInfo, err := os.Stat(filepath.Join(tempRoot, filepath.FromSlash(manifest.Icon)))
		if err != nil || !iconInfo.Mode().IsRegular() {
			return InstalledExtension{}, errors.New("extension icon is missing from package")
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return InstalledExtension{}, err
	}
	installedAt := time.Now().UTC().Format(time.RFC3339)
	state, err := m.loadRegistry()
	if err != nil {
		return InstalledExtension{}, err
	}
	previous := state.Extensions[manifest.ID]
	backupRoot := ""
	backupTarget := ""
	if targetExists {
		backupRoot, err = os.MkdirTemp(m.root, ".replace-*")
		if err != nil {
			return InstalledExtension{}, err
		}
		defer os.RemoveAll(backupRoot)
		backupTarget = filepath.Join(backupRoot, manifest.Version)
		if err := os.Rename(target, backupTarget); err != nil {
			return InstalledExtension{}, fmt.Errorf("stage installed extension replacement: %w", err)
		}
	}
	if err := os.Rename(tempRoot, target); err != nil {
		if backupTarget != "" {
			_ = os.Rename(backupTarget, target)
		}
		return InstalledExtension{}, fmt.Errorf("activate extension package: %w", err)
	}
	state.Extensions[manifest.ID] = registryEntry{
		Version:     manifest.Version,
		Enabled:     previous.Enabled,
		InstalledAt: installedAt,
	}
	if err := m.saveRegistry(state); err != nil {
		_ = os.RemoveAll(target)
		if backupTarget != "" {
			_ = os.Rename(backupTarget, target)
		}
		return InstalledExtension{}, err
	}
	installed := InstalledExtension{
		Manifest:    manifest,
		Path:        target,
		Icon:        ResolveIcon(target, manifest),
		Enabled:     previous.Enabled,
		InstalledAt: installedAt,
	}
	doc, trusted, _, cacheErr := newRegistryClientWithRoots(m.root, "", m.trustRoots).LoadCached()
	if cacheErr == nil && trusted {
		installed.Verified, installed.Revoked, installed.RevokeReason = VerifyInstalledExtension(doc, trusted, installed)
	}
	return installed, nil
}

// SetActiveVersion selects an installed version without deleting the rollback version.
func (m *Manager) SetActiveVersion(extensionID, version string) error {
	if !extensionIDPattern.MatchString(extensionID) || !extensionVersionPattern.MatchString(version) {
		return errors.New("invalid extension id or version")
	}
	path := filepath.Join(m.root, extensionID, version)
	manifestData, err := os.ReadFile(filepath.Join(path, manifestFileName))
	if err != nil {
		return fmt.Errorf("extension version is not installed: %w", err)
	}
	manifest, err := ParseManifest(manifestData)
	if err != nil {
		return err
	}
	if manifest.ID != extensionID || manifest.Version != version {
		return errors.New("installed extension identity does not match its directory")
	}
	state, err := m.loadRegistry()
	if err != nil {
		return err
	}
	entry, exists := state.Extensions[extensionID]
	if !exists {
		return fmt.Errorf("extension not installed: %s", extensionID)
	}
	entry.Version = version
	state.Extensions[extensionID] = entry
	return m.saveRegistry(state)
}

// Uninstall removes every installed version of a disabled extension.
func (m *Manager) Uninstall(extensionID string) error {
	if !extensionIDPattern.MatchString(extensionID) {
		return errors.New("invalid extension id")
	}
	state, err := m.loadRegistry()
	if err != nil {
		return err
	}
	entry, exists := state.Extensions[extensionID]
	if !exists {
		return fmt.Errorf("extension not installed: %s", extensionID)
	}
	if entry.Enabled {
		return errors.New("disable the extension before uninstalling it")
	}
	target := filepath.Join(m.root, extensionID)
	root, err := filepath.Abs(m.root)
	if err != nil {
		return err
	}
	resolved, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(resolved, root+string(os.PathSeparator)) {
		return errors.New("extension uninstall path escapes the extension root")
	}
	if err := os.RemoveAll(resolved); err != nil {
		return err
	}
	delete(state.Extensions, extensionID)
	return m.saveRegistry(state)
}

// SetEnabled updates whether an installed extension may be started.
func (m *Manager) SetEnabled(extensionID string, enabled bool) error {
	state, err := m.loadRegistry()
	if err != nil {
		return err
	}
	entry, exists := state.Extensions[extensionID]
	if !exists {
		return fmt.Errorf("extension not installed: %s", extensionID)
	}
	entry.Enabled = enabled
	state.Extensions[extensionID] = entry
	return m.saveRegistry(state)
}

// List returns the active version of every installed extension.
func (m *Manager) List() ([]InstalledExtension, error) {
	state, err := m.loadRegistry()
	if err != nil {
		return nil, err
	}
	doc, trusted, _, cacheErr := newRegistryClientWithRoots(m.root, "", m.trustRoots).LoadCached()
	hasTrustedRegistry := cacheErr == nil && trusted

	result := make([]InstalledExtension, 0, len(state.Extensions))
	for id, entry := range state.Extensions {
		path := filepath.Join(m.root, id, entry.Version)
		manifestData, readErr := os.ReadFile(filepath.Join(path, manifestFileName))
		if readErr != nil {
			result = append(result, invalidInstalledExtension(id, path, entry, nil, fmt.Errorf("read installed extension %s: %w", id, readErr)))
			continue
		}
		manifest, parseErr := ParseManifest(manifestData)
		if parseErr != nil {
			result = append(result, invalidInstalledExtension(id, path, entry, manifestData, parseErr))
			continue
		}
		installed := InstalledExtension{
			Manifest:    manifest,
			Path:        path,
			Icon:        ResolveIcon(path, manifest),
			Enabled:     entry.Enabled,
			InstalledAt: entry.InstalledAt,
		}
		if hasTrustedRegistry {
			installed.Verified, installed.Revoked, installed.RevokeReason = VerifyInstalledExtension(doc, true, installed)
		}
		result = append(result, installed)
	}
	sort.Slice(result, func(left, right int) bool {
		leftName := strings.ToLower(result[left].Manifest.Name)
		rightName := strings.ToLower(result[right].Manifest.Name)
		if leftName != rightName {
			return leftName < rightName
		}
		return result[left].Manifest.ID < result[right].Manifest.ID
	})
	return result, nil
}

func invalidInstalledExtension(id, path string, entry registryEntry, manifestData []byte, validationErr error) InstalledExtension {
	partial := Manifest{}
	if len(manifestData) > 0 {
		_ = json.Unmarshal(manifestData, &partial)
	}
	partial.ID = id
	if strings.TrimSpace(partial.Name) == "" {
		partial.Name = id
	}
	if strings.TrimSpace(partial.Version) == "" {
		partial.Version = entry.Version
	}
	return InstalledExtension{
		Manifest:        partial,
		Path:            path,
		Icon:            ResolveIcon(path, partial),
		Enabled:         false,
		InstalledAt:     entry.InstalledAt,
		ValidationError: validationErr.Error(),
	}
}

func readArchiveManifest(files []*zip.File) (Manifest, error) {
	for _, file := range files {
		if strings.ReplaceAll(file.Name, "\\", "/") != manifestFileName {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			return Manifest{}, err
		}
		data, readErr := io.ReadAll(io.LimitReader(reader, maxExtensionFileSize+1))
		closeErr := reader.Close()
		if readErr != nil {
			return Manifest{}, readErr
		}
		if closeErr != nil {
			return Manifest{}, closeErr
		}
		if len(data) > maxExtensionFileSize {
			return Manifest{}, errors.New("extension manifest is too large")
		}
		return ParseManifest(data)
	}
	return Manifest{}, errors.New("extension package does not contain manifest.json")
}

func extractArchive(files []*zip.File, destination string) error {
	if len(files) > maxExtensionFiles {
		return errors.New("extension package contains too many files")
	}
	var totalSize uint64
	for _, file := range files {
		if !isSafePackagePath(file.Name) {
			return fmt.Errorf("unsafe extension package path %q", file.Name)
		}
		if file.FileInfo().Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("extension package cannot contain symbolic link %q", file.Name)
		}
		if file.UncompressedSize64 > maxExtensionFileSize {
			return fmt.Errorf("extension file is too large: %s", file.Name)
		}
		totalSize += file.UncompressedSize64
		if totalSize > maxExtensionTotalSize {
			return errors.New("extension package is too large")
		}
		target := filepath.Join(destination, filepath.FromSlash(file.Name))
		resolved, err := filepath.Abs(target)
		if err != nil {
			return err
		}
		root, err := filepath.Abs(destination)
		if err != nil {
			return err
		}
		if resolved != root && !strings.HasPrefix(resolved, root+string(os.PathSeparator)) {
			return fmt.Errorf("extension path escapes package root: %s", file.Name)
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := extractFile(file, target); err != nil {
			return err
		}
	}
	return nil
}

func extractFile(file *zip.File, target string) error {
	reader, err := file.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, io.LimitReader(reader, maxExtensionFileSize+1))
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func (m *Manager) loadRegistry() (registry, error) {
	state := registry{Extensions: map[string]registryEntry{}}
	data, err := os.ReadFile(filepath.Join(m.root, registryFileName))
	if errors.Is(err, os.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return state, fmt.Errorf("read extension registry: %w", err)
	}
	if state.Extensions == nil {
		state.Extensions = map[string]registryEntry{}
	}
	return state, nil
}

func (m *Manager) saveRegistry(state registry) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomically(m.root, ".registry-*.json", filepath.Join(m.root, registryFileName), registryFilePermission, data)
}
