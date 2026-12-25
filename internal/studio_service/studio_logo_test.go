package studio_service

import (
	"clustta/internal/constants"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestStudioLogoCacheAndRouting(t *testing.T) {
	cacheDir := t.TempDir()
	prevDirFn := studioLogoDirFn
	studioLogoDirFn = func() (string, error) { return cacheDir, nil }
	t.Cleanup(func() {
		studioLogoDirFn = prevDirFn
		studioLogoCacheMu.Lock()
		studioLogoMem = map[string][]byte{}
		studioLogoCacheMu.Unlock()
	})

	pngV1 := []byte("fake-png-v1")
	pngV2 := []byte("fake-png-v2")
	var current atomic.Value
	current.Store(pngV1)
	var getCalls atomic.Int32
	var lastPath atomic.Value

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastPath.Store(r.URL.Path)
		switch r.Method {
		case http.MethodGet:
			getCalls.Add(1)
			data := current.Load().([]byte)
			if len(data) == 0 {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(data)
		case http.MethodPost:
			current.Store(pngV2)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(StudioLogoMeta{HasLogo: true, LogoMTime: 200})
		case http.MethodDelete:
			current.Store([]byte{})
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(StudioLogoMeta{HasLogo: false, LogoMTime: 0})
		}
	}))
	defer srv.Close()

	// Zero logoMTime skips network and returns empty string.
	uri, err := GetStudioLogo("studio-1", srv.URL, "private", 0)
	if err != nil || uri != "" || getCalls.Load() != 0 {
		t.Fatalf("zero mtime: uri=%q err=%v calls=%d", uri, err, getCalls.Load())
	}

	// First fetch hits private /studio/logo and populates memory + disk cache.
	uri, err = GetStudioLogo("studio-1", srv.URL, "private", 100)
	if err != nil {
		t.Fatalf("first GetStudioLogo: %v", err)
	}
	wantV1 := studioLogoDataURIPrefix + base64.StdEncoding.EncodeToString(pngV1)
	if uri != wantV1 {
		t.Fatalf("got %q, want %q", uri, wantV1)
	}
	if lastPath.Load().(string) != "/studio/logo" {
		t.Fatalf("private path = %q, want /studio/logo", lastPath.Load())
	}
	if getCalls.Load() != 1 {
		t.Fatalf("getCalls = %d, want 1", getCalls.Load())
	}

	// Second fetch with same mtime hits memory cache.
	uri, err = GetStudioLogo("studio-1", srv.URL, "private", 100)
	if err != nil || uri != wantV1 || getCalls.Load() != 1 {
		t.Fatalf("cache hit failed: uri=%q err=%v calls=%d", uri, err, getCalls.Load())
	}

	// Clearing memory cache still hits disk cache.
	studioLogoCacheMu.Lock()
	studioLogoMem = map[string][]byte{}
	studioLogoCacheMu.Unlock()
	uri, err = GetStudioLogo("studio-1", srv.URL, "private", 100)
	if err != nil || uri != wantV1 || getCalls.Load() != 1 {
		t.Fatalf("disk cache hit failed: uri=%q err=%v calls=%d", uri, err, getCalls.Load())
	}

	// Upload updates remote and evicts old cache; fetching new mtime retrieves v2.
	logoFile := filepath.Join(t.TempDir(), "logo.png")
	if err := os.WriteFile(logoFile, pngV2, 0o644); err != nil {
		t.Fatalf("write temp logo: %v", err)
	}
	meta, err := UploadStudioLogo("studio-1", srv.URL, "private", logoFile)
	if err != nil || !meta.HasLogo || meta.LogoMTime != 200 {
		t.Fatalf("UploadStudioLogo: meta=%+v err=%v", meta, err)
	}
	uri, err = GetStudioLogo("studio-1", srv.URL, "private", 200)
	if err != nil {
		t.Fatalf("fetch v2: %v", err)
	}
	wantV2 := studioLogoDataURIPrefix + base64.StdEncoding.EncodeToString(pngV2)
	if uri != wantV2 || getCalls.Load() != 2 {
		t.Fatalf("after upload: uri=%q calls=%d", uri, getCalls.Load())
	}

	// Delete evicts cache; 404 returns empty string without error.
	delMeta, err := DeleteStudioLogo("studio-1", srv.URL, "private")
	if err != nil || delMeta.HasLogo || delMeta.LogoMTime != 0 {
		t.Fatalf("DeleteStudioLogo: meta=%+v err=%v", delMeta, err)
	}
	uri, err = GetStudioLogo("studio-1", srv.URL, "private", 201)
	if err != nil || uri != "" {
		t.Fatalf("after delete 404: uri=%q err=%v", uri, err)
	}

	// Cloud routing targets /studio/{studio_id}/logo on constants.HOST.
	prevHost := constants.HOST
	constants.HOST = srv.URL
	t.Cleanup(func() { constants.HOST = prevHost })
	endpoint, err := resolveStudioLogoEndpoint("cloud-id-1", "", "cloud")
	if err != nil || !strings.HasSuffix(endpoint, "/studio/cloud-id-1/logo") {
		t.Fatalf("cloud endpoint = %q err=%v", endpoint, err)
	}
}
