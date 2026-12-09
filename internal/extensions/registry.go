package extensions

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	catalogCacheFileName    = "catalog-cache.json"
	catalogCacheSigFileName = "catalog-cache.json.sig"
	registrySchemaVersion   = 1
	maxRegistryBodySize     = 2 << 20
	registryFetchTimeout    = 15 * time.Second
	packageDownloadTimeout  = 60 * time.Second
	maxHTTPRedirects        = 5
	catalogCacheTTL         = 15 * time.Minute
	semVerCorePartCount     = 3

	VersionStatusActive     = "active"
	VersionStatusDeprecated = "deprecated"
	VersionStatusRevoked    = "revoked"
)

// RegistryDocument represents the published extension catalog payload.
type RegistryDocument struct {
	SchemaVersion int                 `json:"schemaVersion"`
	GeneratedAt   string              `json:"generatedAt"`
	Extensions    []RegistryExtension `json:"extensions"`
}

// RegistryExtension describes one extension and its published versions.
type RegistryExtension struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Publisher   RegistryPublisher `json:"publisher"`
	Versions    []RegistryVersion `json:"versions"`
}

// RegistryPublisher identifies the maintainer of an extension entry.
type RegistryPublisher struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RegistryVersion describes one downloadable release of an extension.
type RegistryVersion struct {
	Version               string `json:"version"`
	MinimumClusttaVersion string `json:"minimumClusttaVersion"`
	DownloadURL           string `json:"downloadUrl"`
	PackageSHA256         string `json:"packageSha256"`
	ContentSHA256         string `json:"contentSha256"`
	PublishedAt           string `json:"publishedAt"`
	Status                string `json:"status"`
	Reason                string `json:"reason,omitempty"`
	ReplacementVersion    string `json:"replacementVersion,omitempty"`
}

// CatalogEntry is the UI-ready view of a catalog extension merged with local install state.
type CatalogEntry struct {
	ID                    string            `json:"id"`
	Name                  string            `json:"name"`
	Description           string            `json:"description,omitempty"`
	Publisher             RegistryPublisher `json:"publisher"`
	LatestVersion         string            `json:"latestVersion"`
	MinimumClusttaVersion string            `json:"minimumClusttaVersion"`
	DownloadURL           string            `json:"downloadUrl"`
	PackageSHA256         string            `json:"packageSha256"`
	ContentSHA256         string            `json:"contentSha256"`
	PublishedAt           string            `json:"publishedAt"`
	Status                string            `json:"status"`
	Reason                string            `json:"reason,omitempty"`
	ReplacementVersion    string            `json:"replacementVersion,omitempty"`
	Compatible            bool              `json:"compatible"`
	Installed             bool              `json:"installed"`
	InstalledVersion      string            `json:"installedVersion,omitempty"`
	UpdateAvailable       bool              `json:"updateAvailable"`
	Revoked               bool              `json:"revoked"`
}

// CatalogState is returned to the UI with catalog entries and cache/trust status.
type CatalogState struct {
	Entries     []CatalogEntry `json:"entries"`
	Verified    bool           `json:"verified"`
	Stale       bool           `json:"stale"`
	GeneratedAt string         `json:"generatedAt,omitempty"`
	Error       string         `json:"error,omitempty"`
}

// RegistryClient fetches, verifies, caches, and downloads extension catalog entries.
type RegistryClient struct {
	root       string
	url        string
	roots      []TrustRoot
	httpClient *http.Client
}

// NewRegistryClient constructs a RegistryClient using official embedded trust roots.
func NewRegistryClient(root, registryURL string) *RegistryClient {
	return newRegistryClientWithRoots(root, registryURL, OfficialTrustRoots())
}

func newRegistryClientWithRoots(root, registryURL string, roots []TrustRoot) *RegistryClient {
	client := &RegistryClient{
		root:  root,
		url:   strings.TrimSpace(registryURL),
		roots: roots,
	}
	client.httpClient = &http.Client{
		Timeout: registryFetchTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxHTTPRedirects {
				return errors.New("too many redirects")
			}
			return validateFetchURL(req.URL.String())
		},
	}
	return client
}

// LoadCached reads the cached catalog and verifies its detached signature if present.
func (c *RegistryClient) LoadCached() (RegistryDocument, bool, time.Time, error) {
	cachePath := filepath.Join(c.root, catalogCacheFileName)
	info, err := os.Stat(cachePath)
	if err != nil {
		return RegistryDocument{}, false, time.Time{}, err
	}
	rawPayload, err := os.ReadFile(cachePath)
	if err != nil {
		return RegistryDocument{}, false, time.Time{}, err
	}
	doc, err := parseRegistryDocument(rawPayload)
	if err != nil {
		return RegistryDocument{}, false, time.Time{}, err
	}
	rawSig, sigErr := os.ReadFile(filepath.Join(c.root, catalogCacheSigFileName))
	if sigErr != nil {
		return doc, false, info.ModTime(), nil
	}
	_, verified := VerifyRegistrySignature(rawPayload, rawSig, c.roots)
	return doc, verified, info.ModTime(), nil
}

// FetchAndCache downloads the remote catalog and optional signature, verifying before trusting.
func (c *RegistryClient) FetchAndCache() (RegistryDocument, bool, error) {
	if c.url == "" {
		return RegistryDocument{}, false, errors.New("registry URL is not configured")
	}
	rawPayload, status, err := c.fetchBytes(c.url, maxRegistryBodySize)
	if err != nil {
		return RegistryDocument{}, false, err
	}
	if status != http.StatusOK {
		return RegistryDocument{}, false, fmt.Errorf("fetch registry: HTTP %d", status)
	}
	doc, err := parseRegistryDocument(rawPayload)
	if err != nil {
		return RegistryDocument{}, false, err
	}

	rawSig, sigStatus, sigErr := c.fetchBytes(c.url+".sig", maxRegistryBodySize)
	verified := false
	hasSig := false
	if sigErr == nil && sigStatus == http.StatusOK {
		hasSig = true
		envelope, ok := VerifyRegistrySignature(rawPayload, rawSig, c.roots)
		if !ok {
			if _, hasRoot := findTrustedPublicKey(envelope.KeyID, c.roots); hasRoot {
				return RegistryDocument{}, false, errors.New("registry signature verification failed")
			}
		} else {
			verified = true
		}
	} else if sigErr == nil && sigStatus != http.StatusNotFound {
		return RegistryDocument{}, false, fmt.Errorf("fetch registry signature: HTTP %d", sigStatus)
	}

	if err := writeFileAtomically(c.root, ".catalog-*.json", filepath.Join(c.root, catalogCacheFileName), registryFilePermission, rawPayload); err != nil {
		return RegistryDocument{}, false, err
	}
	sigCachePath := filepath.Join(c.root, catalogCacheSigFileName)
	if hasSig {
		if err := writeFileAtomically(c.root, ".catalog-*.sig", sigCachePath, registryFilePermission, rawSig); err != nil {
			return RegistryDocument{}, false, err
		}
	} else {
		_ = os.Remove(sigCachePath)
	}
	return doc, verified, nil
}

// GetCatalog returns catalog entries merged with local install state, caching and falling back safely.
func (c *RegistryClient) GetCatalog(installed []InstalledExtension, currentClusttaVersion string, forceRefresh bool) (CatalogState, error) {
	doc, verified, modTime, cacheErr := c.LoadCached()
	stale := false
	var fetchErr error

	if forceRefresh || cacheErr != nil || time.Since(modTime) >= catalogCacheTTL {
		freshDoc, freshVerified, err := c.FetchAndCache()
		if err == nil {
			doc = freshDoc
			verified = freshVerified
		} else {
			fetchErr = err
			stale = true
			if cacheErr != nil {
				return CatalogState{
					Entries: []CatalogEntry{},
					Stale:   true,
					Error:   err.Error(),
				}, nil
			}
		}
	}

	state := CatalogState{
		Entries:     buildCatalogEntries(doc, installed, currentClusttaVersion),
		Verified:    verified,
		Stale:       stale,
		GeneratedAt: doc.GeneratedAt,
	}
	if fetchErr != nil {
		state.Error = fetchErr.Error()
	}
	return state, nil
}

// FindVersion locates an extension version in the cached catalog, fetching if needed.
func (c *RegistryClient) FindVersion(extensionID, version string) (RegistryVersion, error) {
	doc, _, _, err := c.LoadCached()
	if err == nil {
		if ver, ok := lookupRegistryVersion(doc, extensionID, version); ok {
			return ver, nil
		}
	}
	freshDoc, _, fetchErr := c.FetchAndCache()
	if fetchErr != nil {
		return RegistryVersion{}, fetchErr
	}
	ver, ok := lookupRegistryVersion(freshDoc, extensionID, version)
	if !ok {
		return RegistryVersion{}, fmt.Errorf("extension %s %s not found in catalog", extensionID, version)
	}
	return ver, nil
}

// DownloadPackage downloads a .clx package to a temp file and verifies its SHA-256 digest.
func (c *RegistryClient) DownloadPackage(downloadURL, expectedSHA256 string) (string, error) {
	if strings.TrimSpace(expectedSHA256) == "" {
		return "", errors.New("catalog entry is missing package SHA-256 digest")
	}
	if err := validateFetchURL(downloadURL); err != nil {
		return "", err
	}

	req, err := http.NewRequest(http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", err
	}
	downloadClient := &http.Client{
		Timeout:       packageDownloadTimeout,
		CheckRedirect: c.httpClient.CheckRedirect,
	}
	resp, err := downloadClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("download extension package: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download extension package: HTTP %d", resp.StatusCode)
	}

	temp, err := os.CreateTemp("", "clustta-ext-*.clx")
	if err != nil {
		return "", err
	}
	tempPath := temp.Name()
	written, copyErr := io.Copy(temp, io.LimitReader(resp.Body, maxExtensionTotalSize+1))
	closeErr := temp.Close()
	if copyErr != nil {
		_ = os.Remove(tempPath)
		return "", fmt.Errorf("download extension package: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(tempPath)
		return "", closeErr
	}
	if written > maxExtensionTotalSize {
		_ = os.Remove(tempPath)
		return "", errors.New("downloaded extension package exceeds maximum allowed size")
	}

	actualSHA256, err := FileSHA256(tempPath)
	if err != nil {
		_ = os.Remove(tempPath)
		return "", err
	}
	if !strings.EqualFold(actualSHA256, strings.TrimSpace(expectedSHA256)) {
		_ = os.Remove(tempPath)
		return "", errors.New("downloaded extension package SHA-256 digest does not match catalog")
	}
	return tempPath, nil
}

// VerifyInstalledExtension verifies an installed extension folder against a trusted registry document.
func VerifyInstalledExtension(doc RegistryDocument, trusted bool, ext InstalledExtension) (bool, bool, string) {
	if !trusted || ext.ValidationError != "" {
		return false, false, ""
	}
	ver, ok := lookupRegistryVersion(doc, ext.Manifest.ID, ext.Manifest.Version)
	if !ok {
		return false, false, ""
	}
	actualContentSHA256, err := ContentSHA256(ext.Path)
	if err != nil || !strings.EqualFold(actualContentSHA256, ver.ContentSHA256) {
		return false, false, ""
	}
	if ver.Status == VersionStatusRevoked {
		return false, true, ver.Reason
	}
	return true, false, ""
}

// FileSHA256 computes the lowercase hex SHA-256 digest of a file.
func FileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// ContentSHA256 computes the deterministic directory digest matching the catalog builder.
func ContentSHA256(dir string) (string, error) {
	files := []string{}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(relative))
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)

	outer := sha256.New()
	for _, name := range files {
		fileDigest, err := FileSHA256(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			return "", err
		}
		if _, err := fmt.Fprintf(outer, "%s\n%s\n", name, fileDigest); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(outer.Sum(nil)), nil
}

func (c *RegistryClient) fetchBytes(rawURL string, maxBytes int64) ([]byte, int, error) {
	if err := validateFetchURL(rawURL); err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if int64(len(body)) > maxBytes {
		return nil, resp.StatusCode, errors.New("registry response exceeds maximum allowed size")
	}
	return body, resp.StatusCode, nil
}

func validateFetchURL(rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	if parsed.Scheme != "https" {
		return fmt.Errorf("registry URL must use HTTPS: %s", rawURL)
	}
	return nil
}

func parseRegistryDocument(raw []byte) (RegistryDocument, error) {
	var doc RegistryDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return RegistryDocument{}, fmt.Errorf("decode registry: %w", err)
	}
	if doc.SchemaVersion != registrySchemaVersion {
		return RegistryDocument{}, fmt.Errorf("unsupported registry schema version %d", doc.SchemaVersion)
	}
	return doc, nil
}

func lookupRegistryVersion(doc RegistryDocument, extensionID, version string) (RegistryVersion, bool) {
	for _, ext := range doc.Extensions {
		if ext.ID != extensionID {
			continue
		}
		for _, ver := range ext.Versions {
			if ver.Version == version {
				return ver, true
			}
		}
	}
	return RegistryVersion{}, false
}

func buildCatalogEntries(doc RegistryDocument, installed []InstalledExtension, currentClusttaVersion string) []CatalogEntry {
	installedMap := make(map[string]InstalledExtension, len(installed))
	for _, ext := range installed {
		installedMap[ext.Manifest.ID] = ext
	}

	entries := make([]CatalogEntry, 0, len(doc.Extensions))
	for _, ext := range doc.Extensions {
		chosen, compatible, ok := selectCatalogVersion(ext.Versions, currentClusttaVersion)
		if !ok {
			continue
		}
		entry := CatalogEntry{
			ID:                    ext.ID,
			Name:                  ext.Name,
			Description:           ext.Description,
			Publisher:             ext.Publisher,
			LatestVersion:         chosen.Version,
			MinimumClusttaVersion: chosen.MinimumClusttaVersion,
			DownloadURL:           chosen.DownloadURL,
			PackageSHA256:         chosen.PackageSHA256,
			ContentSHA256:         chosen.ContentSHA256,
			PublishedAt:           chosen.PublishedAt,
			Status:                chosen.Status,
			Reason:                chosen.Reason,
			ReplacementVersion:    chosen.ReplacementVersion,
			Compatible:            compatible,
			Revoked:               chosen.Status == VersionStatusRevoked,
		}
		if local, exists := installedMap[ext.ID]; exists {
			entry.Installed = true
			entry.InstalledVersion = local.Manifest.Version
			entry.UpdateAvailable = compatible &&
				chosen.Status != VersionStatusRevoked &&
				CompareSemVer(chosen.Version, local.Manifest.Version) > 0
			if localVer, found := lookupRegistryVersion(doc, ext.ID, local.Manifest.Version); found && localVer.Status == VersionStatusRevoked {
				entry.Revoked = true
			}
		}
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		leftName := strings.ToLower(entries[i].Name)
		rightName := strings.ToLower(entries[j].Name)
		if leftName != rightName {
			return leftName < rightName
		}
		return entries[i].ID < entries[j].ID
	})
	return entries
}

func selectCatalogVersion(versions []RegistryVersion, currentClusttaVersion string) (RegistryVersion, bool, bool) {
	if len(versions) == 0 {
		return RegistryVersion{}, false, false
	}
	sorted := append([]RegistryVersion(nil), versions...)
	sort.Slice(sorted, func(i, j int) bool {
		return CompareSemVer(sorted[i].Version, sorted[j].Version) > 0
	})
	for _, ver := range sorted {
		if ver.Status == VersionStatusRevoked {
			continue
		}
		if IsVersionCompatible(currentClusttaVersion, ver.MinimumClusttaVersion) {
			return ver, true, true
		}
	}
	for _, ver := range sorted {
		if ver.Status != VersionStatusRevoked {
			return ver, false, true
		}
	}
	return sorted[0], IsVersionCompatible(currentClusttaVersion, sorted[0].MinimumClusttaVersion), true
}

// IsVersionCompatible reports whether currentClusttaVersion satisfies minimumClusttaVersion.
func IsVersionCompatible(currentClusttaVersion, minimumClusttaVersion string) bool {
	current := strings.TrimSpace(currentClusttaVersion)
	minimum := strings.TrimSpace(minimumClusttaVersion)
	if current == "" || current == "dev" || minimum == "" {
		return true
	}
	return CompareSemVer(current, minimum) >= 0
}

type parsedSemVer struct {
	core       [semVerCorePartCount]int
	prerelease []string
	valid      bool
}

// CompareSemVer compares two SemVer strings returning 1, 0, or -1.
func CompareSemVer(left, right string) int {
	a := parseSemVer(left)
	b := parseSemVer(right)
	if !a.valid || !b.valid {
		return strings.Compare(left, right)
	}
	for i := 0; i < semVerCorePartCount; i++ {
		if a.core[i] != b.core[i] {
			if a.core[i] > b.core[i] {
				return 1
			}
			return -1
		}
	}
	if len(a.prerelease) == 0 && len(b.prerelease) == 0 {
		return 0
	}
	if len(a.prerelease) == 0 {
		return 1
	}
	if len(b.prerelease) == 0 {
		return -1
	}
	return comparePrerelease(a.prerelease, b.prerelease)
}

func parseSemVer(raw string) parsedSemVer {
	clean := strings.TrimPrefix(strings.SplitN(strings.TrimSpace(raw), "+", 2)[0], "v")
	coreAndPre := strings.SplitN(clean, "-", 2)
	parts := strings.Split(coreAndPre[0], ".")
	if len(parts) != semVerCorePartCount {
		return parsedSemVer{}
	}
	result := parsedSemVer{valid: true}
	for i, part := range parts {
		num, err := strconv.Atoi(part)
		if err != nil || num < 0 {
			return parsedSemVer{}
		}
		result.core[i] = num
	}
	if len(coreAndPre) == 2 && coreAndPre[1] != "" {
		result.prerelease = strings.Split(coreAndPre[1], ".")
	}
	return result
}

func comparePrerelease(a, b []string) int {
	limit := len(a)
	if len(b) < limit {
		limit = len(b)
	}
	for i := 0; i < limit; i++ {
		if a[i] == b[i] {
			continue
		}
		numA, errA := strconv.Atoi(a[i])
		numB, errB := strconv.Atoi(b[i])
		if errA == nil && errB == nil {
			if numA > numB {
				return 1
			}
			return -1
		}
		if errA == nil {
			return -1
		}
		if errB == nil {
			return 1
		}
		return strings.Compare(a[i], b[i])
	}
	if len(a) > len(b) {
		return 1
	}
	if len(a) < len(b) {
		return -1
	}
	return 0
}

func writeFileAtomically(dir, pattern, finalPath string, perm os.FileMode, data []byte) error {
	temp, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(perm); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, finalPath); err == nil {
		return nil
	}
	if err := os.Remove(finalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(tempPath, finalPath)
}
