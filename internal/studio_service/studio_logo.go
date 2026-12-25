package studio_service

import (
	"bytes"
	"clustta/internal/auth_service"
	"clustta/internal/constants"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	MaxStudioLogoUploadBytes = 5 << 20
	studioLogoDataURIPrefix  = "data:image/png;base64,"
)

type StudioLogoMeta struct {
	HasLogo   bool  `json:"has_logo"`
	LogoMTime int64 `json:"logo_mtime"`
}

var (
	studioLogoCacheMu sync.RWMutex
	studioLogoMem     = map[string][]byte{}
	studioLogoDirFn   = defaultStudioLogoCacheDir
)

func defaultStudioLogoCacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "clustta", "studio-logos"), nil
}

func studioLogoCacheKey(studioId string, logoMTime int64) string {
	return fmt.Sprintf("%s:%d", studioId, logoMTime)
}

func studioLogoFilePrefix(studioId string) string {
	sum := sha256.Sum256([]byte(studioId))
	return hex.EncodeToString(sum[:8])
}

func studioLogoDiskPath(dir, studioId string, logoMTime int64) string {
	return filepath.Join(dir, fmt.Sprintf("%s_%d.png", studioLogoFilePrefix(studioId), logoMTime))
}

func evictStudioLogoCache(studioId string) {
	prefix := studioId + ":"
	studioLogoCacheMu.Lock()
	for k := range studioLogoMem {
		if strings.HasPrefix(k, prefix) {
			delete(studioLogoMem, k)
		}
	}
	studioLogoCacheMu.Unlock()

	dir, err := studioLogoDirFn()
	if err != nil {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	filePrefix := studioLogoFilePrefix(studioId) + "_"
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), filePrefix) {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}

func resolveStudioLogoEndpoint(studioId, studioUrl, hostingMode string) (string, error) {
	if hostingMode == "private" || (hostingMode != "cloud" && strings.TrimSpace(studioUrl) != "") {
		base := strings.TrimRight(strings.TrimSpace(studioUrl), "/")
		if base == "" {
			return "", fmt.Errorf("no studio URL provided")
		}
		return base + "/studio/logo", nil
	}
	if strings.TrimSpace(studioId) == "" {
		return "", fmt.Errorf("no studio ID provided")
	}
	return strings.TrimRight(constants.HOST, "/") + "/studio/" + url.PathEscape(studioId) + "/logo", nil
}

func attachStudioLogoAuth(req *http.Request) {
	req.Header.Set("Clustta-Agent", constants.USER_AGENT)
	token, err := auth_service.GetToken()
	if err != nil {
		return
	}
	if token.SessionId != "" {
		req.Header.Set("Cookie", fmt.Sprintf("session=%s", token.SessionId))
	}
	auth_service.AttachBearerToken(req)
}

func encodeLogoDataURI(data []byte) string {
	return studioLogoDataURIPrefix + base64.StdEncoding.EncodeToString(data)
}

// GetStudioLogo returns a data URI for the studio logo, cached by (studioId, logoMTime).
// Returns an empty string with nil error when no logo is set.
func GetStudioLogo(studioId, studioUrl, hostingMode string, logoMTime int64) (string, error) {
	if logoMTime <= 0 || strings.TrimSpace(studioId) == "" {
		return "", nil
	}
	key := studioLogoCacheKey(studioId, logoMTime)

	studioLogoCacheMu.RLock()
	if cached, ok := studioLogoMem[key]; ok {
		studioLogoCacheMu.RUnlock()
		return encodeLogoDataURI(cached), nil
	}
	studioLogoCacheMu.RUnlock()

	if dir, err := studioLogoDirFn(); err == nil {
		diskPath := studioLogoDiskPath(dir, studioId, logoMTime)
		if data, readErr := os.ReadFile(diskPath); readErr == nil && len(data) > 0 {
			studioLogoCacheMu.Lock()
			studioLogoMem[key] = data
			studioLogoCacheMu.Unlock()
			return encodeLogoDataURI(data), nil
		}
	}

	endpoint, err := resolveStudioLogoEndpoint(studioId, studioUrl, hostingMode)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	attachStudioLogoAuth(req)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("failed to fetch studio logo: status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxStudioLogoUploadBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", nil
	}

	studioLogoCacheMu.Lock()
	studioLogoMem[key] = data
	studioLogoCacheMu.Unlock()

	if dir, err := studioLogoDirFn(); err == nil {
		if mkErr := os.MkdirAll(dir, 0o755); mkErr == nil {
			_ = os.WriteFile(studioLogoDiskPath(dir, studioId, logoMTime), data, 0o644)
		}
	}

	return encodeLogoDataURI(data), nil
}

// UploadStudioLogo uploads a PNG/JPEG file to the studio server and updates the local cache.
func UploadStudioLogo(studioId, studioUrl, hostingMode, filePath string) (StudioLogoMeta, error) {
	if strings.TrimSpace(filePath) == "" {
		return StudioLogoMeta{}, fmt.Errorf("logo file path is required")
	}
	stat, err := os.Stat(filePath)
	if err != nil {
		return StudioLogoMeta{}, err
	}
	if stat.Size() > MaxStudioLogoUploadBytes {
		return StudioLogoMeta{}, fmt.Errorf("logo exceeds 5 MB limit")
	}

	fileData, err := os.ReadFile(filePath)
	if err != nil {
		return StudioLogoMeta{}, err
	}

	endpoint, err := resolveStudioLogoEndpoint(studioId, studioUrl, hostingMode)
	if err != nil {
		return StudioLogoMeta{}, err
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("logo", filepath.Base(filePath))
	if err != nil {
		return StudioLogoMeta{}, err
	}
	if _, err := part.Write(fileData); err != nil {
		return StudioLogoMeta{}, err
	}
	if err := writer.Close(); err != nil {
		return StudioLogoMeta{}, err
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, &body)
	if err != nil {
		return StudioLogoMeta{}, err
	}
	attachStudioLogoAuth(req)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return StudioLogoMeta{}, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return StudioLogoMeta{}, err
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return StudioLogoMeta{}, fmt.Errorf("studio server does not support custom logos yet")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return StudioLogoMeta{}, fmt.Errorf("failed to upload studio logo: status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	var meta StudioLogoMeta
	if err := json.Unmarshal(respBody, &meta); err != nil {
		return StudioLogoMeta{}, fmt.Errorf("failed to decode logo metadata: %w", err)
	}

	evictStudioLogoCache(studioId)
	return meta, nil
}

// DeleteStudioLogo removes the studio logo on the server and clears local cache entries.
func DeleteStudioLogo(studioId, studioUrl, hostingMode string) (StudioLogoMeta, error) {
	endpoint, err := resolveStudioLogoEndpoint(studioId, studioUrl, hostingMode)
	if err != nil {
		return StudioLogoMeta{}, err
	}

	req, err := http.NewRequest(http.MethodDelete, endpoint, nil)
	if err != nil {
		return StudioLogoMeta{}, err
	}
	attachStudioLogoAuth(req)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return StudioLogoMeta{}, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return StudioLogoMeta{}, err
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return StudioLogoMeta{}, fmt.Errorf("studio server does not support custom logos yet")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return StudioLogoMeta{}, fmt.Errorf("failed to remove studio logo: status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	var meta StudioLogoMeta
	if len(bytes.TrimSpace(respBody)) > 0 {
		if err := json.Unmarshal(respBody, &meta); err != nil {
			return StudioLogoMeta{}, fmt.Errorf("failed to decode logo metadata: %w", err)
		}
	}

	evictStudioLogoCache(studioId)
	return meta, nil
}
