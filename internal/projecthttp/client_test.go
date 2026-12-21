package projecthttp

import (
	"bytes"
	"clustta/internal/compatibility"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDoDeclaresCurrentAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get(compatibility.APIVersionHeader); got != compatibility.CurrentAPIVersion {
			t.Fatalf("expected API %s, got %s", compatibility.CurrentAPIVersion, got)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	request, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := New(server.Client()).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
}

func TestDoRetriesWithHighestMutualAPI(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		version := r.Header.Get(compatibility.APIVersionHeader)
		if requests == 1 {
			if version != compatibility.CurrentAPIVersion {
				t.Fatalf("expected initial API %s, got %s", compatibility.CurrentAPIVersion, version)
			}
			w.WriteHeader(http.StatusUpgradeRequired)
			json.NewEncoder(w).Encode(compatibility.UnsupportedAPIError{
				Code:              compatibility.UnsupportedCode,
				SupportedVersions: []string{compatibility.LegacyAPIVersion, compatibility.PreviousAPIVersion},
			})
			return
		}
		if version != compatibility.PreviousAPIVersion {
			t.Fatalf("expected fallback API %s, got %s", compatibility.PreviousAPIVersion, version)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != "payload" {
			t.Fatalf("expected replayed payload, got %q", string(body))
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	request, err := http.NewRequest(http.MethodPost, server.URL+"/project", bytes.NewBufferString("payload"))
	if err != nil {
		t.Fatal(err)
	}
	response, err := New(server.Client()).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("expected successful retry, got %d", response.StatusCode)
	}
	if version := VersionForURL(server.URL); version != compatibility.PreviousAPIVersion {
		t.Fatalf("expected stored API %s, got %s", compatibility.PreviousAPIVersion, version)
	}
}

func TestDoPreservesSelectedAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get(compatibility.APIVersionHeader); got != compatibility.LegacyAPIVersion {
			t.Fatalf("expected API %s, got %s", compatibility.LegacyAPIVersion, got)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	request, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set(compatibility.APIVersionHeader, compatibility.LegacyAPIVersion)
	response, err := New(server.Client()).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
}

func TestDoUsesNegotiatedStudioAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get(compatibility.APIVersionHeader); got != compatibility.LegacyAPIVersion {
			t.Fatalf("expected negotiated API %s, got %s", compatibility.LegacyAPIVersion, got)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	RegisterAPI(server.URL, compatibility.APIInfo{
		DefaultVersion:    compatibility.LegacyAPIVersion,
		SupportedVersions: []string{compatibility.LegacyAPIVersion},
	})
	request, err := http.NewRequest(http.MethodGet, server.URL+"/project", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := New(server.Client()).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
}

func TestVersionForURLReturnsNegotiatedAPI(t *testing.T) {
	studioURL := "https://old-studio.example"
	RegisterAPI(studioURL, compatibility.APIInfo{
		DefaultVersion:    compatibility.LegacyAPIVersion,
		SupportedVersions: []string{compatibility.LegacyAPIVersion, compatibility.PreviousAPIVersion},
	})
	if version := VersionForURL(studioURL + "/project"); version != compatibility.PreviousAPIVersion {
		t.Fatalf("expected API %s, got %s", compatibility.PreviousAPIVersion, version)
	}
}

func TestSupportsReplicaSyncCapabilityGating(t *testing.T) {
	unregistered := "https://cloud.example/user/u1/proj"
	if !SupportsReplicaSync(unregistered) {
		t.Fatal("expected unregistered cloud URL to allow replica sync")
	}

	partial := "https://partial.example"
	RegisterAPI(partial, compatibility.APIInfo{
		DefaultVersion:    compatibility.CurrentAPIVersion,
		SupportedVersions: []string{compatibility.CurrentAPIVersion},
		CapabilitiesByVersion: map[string][]string{
			compatibility.CurrentAPIVersion: {compatibility.DurableTrashCapability},
		},
	})
	if SupportsReplicaSync(partial + "/proj") {
		t.Fatal("expected host without replica_sync capability to disallow replica sync")
	}

	full := "https://full.example"
	RegisterAPI(full, compatibility.Info())
	if !SupportsReplicaSync(full + "/proj") {
		t.Fatal("expected full capability host to allow replica sync")
	}
}
