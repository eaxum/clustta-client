package sync_service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"clustta/internal/auth_service"
	"clustta/internal/project_index"
	"clustta/internal/repository"
)

func TestReadLocalListingReusesUnchangedMetadata(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "test.clst")
	if err := os.WriteFile(path, []byte("deliberately invalid source"), 0o600); err != nil {
		t.Fatal(err)
	}
	canonical, fingerprint, err := projectindex.LocalFingerprint(path)
	if err != nil {
		t.Fatal(err)
	}
	canonicalRoot := filepath.Dir(canonical)
	cached := map[string]projectindex.LocalListing{
		canonical: {DatabasePath: canonical, Fingerprint: fingerprint, Project: repository.ProjectInfo{Id: "cached"}, UpdatedAt: "unchanged"},
	}
	listing, err := readLocalListing(path, canonicalRoot, "", "Personal", auth_service.User{Id: "account"}, cached)
	if err != nil || listing.UpdatedAt != "unchanged" {
		t.Fatalf("unchanged listing reopened the source: %#v, %v", listing, err)
	}
	if err = os.WriteFile(path, []byte("changed invalid source with different size"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = readLocalListing(path, canonicalRoot, "", "Personal", auth_service.User{Id: "account"}, cached); err == nil {
		t.Fatal("changed source was not inspected")
	}
}

func TestRemoteListingDistinguishesRevocationFromServerError(t *testing.T) {
	var status atomic.Int32
	status.Store(http.StatusOK)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-session" {
			t.Error("expected captured account credentials")
		}
		code := int(status.Load())
		w.WriteHeader(code)
		if code == http.StatusOK {
			w.Write([]byte("[]"))
		}
	}))
	defer server.Close()
	account := auth_service.AccountToken{SessionId: "test-session"}
	root := t.TempDir()

	success := fetchRemoteListing(context.Background(), account, "Studio", "", "", server.URL, root)
	if success.err != nil || success.revoked || len(success.projects) != 0 {
		t.Fatalf("invalid empty authoritative response: %#v", success)
	}
	status.Store(http.StatusServiceUnavailable)
	failed := fetchRemoteListing(context.Background(), account, "Studio", "", "", server.URL, root)
	if failed.err == nil || failed.revoked {
		t.Fatalf("server failure was treated as revocation: %#v", failed)
	}
	status.Store(http.StatusForbidden)
	revoked := fetchRemoteListing(context.Background(), account, "Studio", "", "", server.URL, root)
	if revoked.err == nil || !revoked.revoked {
		t.Fatalf("confirmed denial was not marked as revoked: %#v", revoked)
	}
}
