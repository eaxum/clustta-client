package manifest

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"clustta/internal/settings"
)

const (
	SchemaVersion    = 1
	ManifestFilename = "clustta.manifest.json"
	LockfileFilename = "clustta.lock"
	LocalDataDirName = ".clustta"
	EnvDataDir       = "CLUSTTA_DATA_DIR"
)

type AssetSpec struct {
	Tag        string `json:"tag,omitempty"`
	Checkpoint string `json:"checkpoint,omitempty"`
}

type Manifest struct {
	Version   int                  `json:"version"`
	Studio    string               `json:"studio"`
	StudioURL string               `json:"studio_url,omitempty"`
	Project   string               `json:"project"`
	OutputDir string               `json:"output_dir,omitempty"`
	Assets    map[string]AssetSpec `json:"assets"`
}

type LockEntry struct {
	AssetID         string `json:"asset_id"`
	AssetPath       string `json:"asset_path"`
	CheckpointID    string `json:"checkpoint_id"`
	ResolvedFromTag string `json:"resolved_from_tag,omitempty"`
	ResolvedFrom    string `json:"resolved_from,omitempty"`
	Size            int64  `json:"size"`
	SHA256          string `json:"sha256"`
	IsDependency    bool   `json:"is_dependency"`
}

type Lockfile struct {
	Version   int         `json:"version"`
	Studio    string      `json:"studio"`
	Project   string      `json:"project"`
	OutputDir string      `json:"output_dir,omitempty"`
	Entries   []LockEntry `json:"entries"`
}

func (m Manifest) NormalizedOutputDir() string {
	out := strings.TrimSpace(m.OutputDir)
	if out == "" {
		return "."
	}
	return filepath.ToSlash(filepath.Clean(out))
}

func (m Manifest) Validate() error {
	if m.Version != SchemaVersion {
		return fmt.Errorf("unsupported manifest version %d (expected %d)", m.Version, SchemaVersion)
	}
	if strings.TrimSpace(m.Studio) == "" {
		return errors.New("manifest studio is required")
	}
	if strings.TrimSpace(m.Project) == "" {
		return errors.New("manifest project is required")
	}
	out := m.NormalizedOutputDir()
	if filepath.IsAbs(out) || out == ".." || strings.HasPrefix(out, "../") {
		return fmt.Errorf("manifest output_dir %q must stay within the repository root", m.OutputDir)
	}
	for assetID, spec := range m.Assets {
		if strings.TrimSpace(assetID) == "" {
			return errors.New("manifest asset ID cannot be empty")
		}
		hasTag := strings.TrimSpace(spec.Tag) != ""
		hasCP := strings.TrimSpace(spec.Checkpoint) != ""
		if hasTag == hasCP {
			return fmt.Errorf("asset %q must specify exactly one of tag or checkpoint", assetID)
		}
	}
	return nil
}

func LoadManifest(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if m.Assets == nil {
		m.Assets = map[string]AssetSpec{}
	}
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func SaveManifest(path string, m Manifest) error {
	if err := m.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0644)
}

func LoadLockfile(path string) (Lockfile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Lockfile{}, err
	}
	var l Lockfile
	if err := json.Unmarshal(data, &l); err != nil {
		return Lockfile{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if l.Version != SchemaVersion {
		return Lockfile{}, fmt.Errorf("unsupported lockfile version %d (expected %d)", l.Version, SchemaVersion)
	}
	return l, nil
}

func SaveLockfile(path string, l Lockfile) error {
	if l.Version == 0 {
		l.Version = SchemaVersion
	}
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0644)
}

// FindManifest walks up from startDir looking for clustta.manifest.json.
func FindManifest(startDir string) (repoRoot string, manifestPath string, found bool, err error) {
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return "", "", false, err
	}
	for {
		candidate := filepath.Join(dir, ManifestFilename)
		if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
			return dir, candidate, true, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", false, nil
		}
		dir = parent
	}
}

// FindLocalDB walks up from startDir looking for a repo-local <dir>/.clustta/*.clst database.
func FindLocalDB(startDir string) (repoRoot string, dbPath string, found bool, err error) {
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return "", "", false, err
	}
	for {
		dotDir := filepath.Join(dir, LocalDataDirName)
		entries, readErr := os.ReadDir(dotDir)
		if readErr == nil {
			matches := make([]string, 0, len(entries))
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".clst") {
					continue
				}
				matches = append(matches, filepath.Join(dotDir, e.Name()))
			}
			if len(matches) > 0 {
				sort.Strings(matches)
				return dir, matches[0], true, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", false, nil
		}
		dir = parent
	}
}

// ResolveDBPath chooses the .clst cache path:
// 1. Explicit cacheDirFlag or CLUSTTA_DATA_DIR
// 2. Existing central Clustta Desktop .clst (if present on disk)
// 3. Repo-local <repoRoot>/.clustta/<project>.clst
func ResolveDBPath(repoRoot string, m Manifest, cacheDirFlag string) string {
	cacheDir := strings.TrimSpace(cacheDirFlag)
	if cacheDir == "" {
		cacheDir = strings.TrimSpace(os.Getenv(EnvDataDir))
	}
	dbName := safeDBName(m.Project) + ".clst"
	if cacheDir != "" {
		return filepath.Join(cacheDir, safeDBName(m.Studio), dbName)
	}
	if sharedDir, err := settings.GetSharedProjectDirectory(); err == nil && sharedDir != "" {
		central := filepath.Join(sharedDir, m.Studio, dbName)
		if info, statErr := os.Stat(central); statErr == nil && !info.IsDir() {
			return central
		}
	}
	return filepath.Join(repoRoot, LocalDataDirName, dbName)
}

func safeDBName(value string) string {
	replacer := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	cleaned := replacer.Replace(strings.TrimSpace(value))
	if cleaned == "" {
		return "project"
	}
	return cleaned
}

func OutputRoot(repoRoot, outputDir string) (string, error) {
	base, err := filepath.Abs(repoRoot)
	if err != nil {
		return "", err
	}
	rel := strings.TrimSpace(outputDir)
	if rel == "" || rel == "." {
		return base, nil
	}
	root := filepath.Clean(filepath.Join(base, filepath.FromSlash(rel)))
	if !isWithinDir(root, base) {
		return "", fmt.Errorf("output_dir %q escapes repository root", outputDir)
	}
	return root, nil
}

func SafeTargetPath(outputRoot, assetPath string) (string, error) {
	cleaned := filepath.Clean(filepath.FromSlash(strings.TrimLeft(assetPath, "/\\")))
	if filepath.IsAbs(cleaned) || cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("asset path %q escapes output directory", assetPath)
	}
	target := filepath.Join(outputRoot, cleaned)
	if !isWithinDir(target, outputRoot) {
		return "", fmt.Errorf("asset path %q escapes output directory", assetPath)
	}
	return target, nil
}

func isWithinDir(target, root string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
