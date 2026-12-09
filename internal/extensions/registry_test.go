package extensions

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestVerifyRegistrySignature(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	roots := []TrustRoot{{
		KeyID:        "test-key",
		Owner:        "Eaxum",
		PublicKeyB64: base64.StdEncoding.EncodeToString(publicKey),
	}}
	payload := []byte(`{"schemaVersion":1,"generatedAt":"2026-12-09T12:00:00Z","extensions":[]}`)
	sigBytes := signTestPayload(t, privateKey, "test-key", payload)

	if _, ok := VerifyRegistrySignature(payload, sigBytes, roots); !ok {
		t.Fatal("expected valid Ed25519 signature to verify")
	}

	tamperedPayload := []byte(`{"schemaVersion":1,"generatedAt":"2026-12-09T12:00:01Z","extensions":[]}`)
	if _, ok := VerifyRegistrySignature(tamperedPayload, sigBytes, roots); ok {
		t.Fatal("expected tampered payload to fail signature verification")
	}

	otherPublic, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	wrongRoots := []TrustRoot{{
		KeyID:        "test-key",
		Owner:        "Eaxum",
		PublicKeyB64: base64.StdEncoding.EncodeToString(otherPublic),
	}}
	if _, ok := VerifyRegistrySignature(payload, sigBytes, wrongRoots); ok {
		t.Fatal("expected wrong public key to fail verification")
	}

	emptyRoots := []TrustRoot{{KeyID: "test-key", Owner: "Eaxum", PublicKeyB64: ""}}
	if _, ok := VerifyRegistrySignature(payload, sigBytes, emptyRoots); ok {
		t.Fatal("expected empty trust root key to fail verification")
	}
}

func TestContentSHA256IsDeterministicAndDetectsChanges(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.js"), []byte("console.log(1);"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	first, err := ContentSHA256(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ContentSHA256(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first == "" || first != second {
		t.Fatalf("expected deterministic content hash, got %q vs %q", first, second)
	}

	if err := os.WriteFile(filepath.Join(dir, "main.js"), []byte("console.log(2);"), 0o600); err != nil {
		t.Fatal(err)
	}
	modified, err := ContentSHA256(dir)
	if err != nil {
		t.Fatal(err)
	}
	if modified == first {
		t.Fatal("expected content hash to change when file contents change")
	}
}

func TestRegistryClientGetCatalogCachesAndFallsBackOnError(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	roots := []TrustRoot{{
		KeyID:        "test-key",
		Owner:        "Eaxum",
		PublicKeyB64: base64.StdEncoding.EncodeToString(publicKey),
	}}

	doc := RegistryDocument{
		SchemaVersion: 1,
		GeneratedAt:   "2026-12-09T12:00:00Z",
		Extensions: []RegistryExtension{{
			ID:        "stairway",
			Name:      "Stairway",
			Publisher: RegistryPublisher{ID: "eaxum", Name: "Eaxum"},
			Versions: []RegistryVersion{{
				Version:               "1.4.0",
				MinimumClusttaVersion: "0.4.43",
				DownloadURL:           "https://example.com/stairway-1.4.0.clx",
				PackageSHA256:         "abc",
				ContentSHA256:         "def",
				PublishedAt:           "2026-12-09T12:00:00Z",
				Status:                VersionStatusActive,
			}},
		}},
	}
	payload, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	sig := signTestPayload(t, privateKey, "test-key", payload)

	failRequests := false
	root := t.TempDir()
	client := newRegistryClientWithRoots(root, "https://registry.example.test/registry.json", roots)
	client.httpClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if failRequests {
			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Body:       io.NopCloser(bytes.NewReader(nil)),
				Header:     make(http.Header),
			}, nil
		}
		switch r.URL.Path {
		case "/registry.json":
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(payload)),
				Header:     make(http.Header),
			}, nil
		case "/registry.json.sig":
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(sig)),
				Header:     make(http.Header),
			}, nil
		default:
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(bytes.NewReader(nil)),
				Header:     make(http.Header),
			}, nil
		}
	})

	state, err := client.GetCatalog(nil, "0.4.43", true)
	if err != nil {
		t.Fatal(err)
	}
	if !state.Verified || state.Stale || len(state.Entries) != 1 || state.Entries[0].LatestVersion != "1.4.0" {
		t.Fatalf("unexpected catalog state: %#v", state)
	}

	failRequests = true
	staleState, err := client.GetCatalog(nil, "0.4.43", true)
	if err != nil {
		t.Fatal(err)
	}
	if !staleState.Stale || !staleState.Verified || staleState.Error == "" || len(staleState.Entries) != 1 {
		t.Fatalf("expected stale verified fallback state, got %#v", staleState)
	}
}

func TestManagerInstallVerifiedChecksDigests(t *testing.T) {
	manifest := validTestManifest()
	files := map[string]string{
		manifestFileName:    marshalTestManifest(t, manifest),
		manifest.Entrypoint: `clustta.register({});`,
	}
	packagePath := createTestPackage(t, files)
	pkgSHA, err := FileSHA256(packagePath)
	if err != nil {
		t.Fatal(err)
	}
	contentDir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(contentDir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	contentSHA, err := ContentSHA256(contentDir)
	if err != nil {
		t.Fatal(err)
	}

	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.InstallVerified(packagePath, manifest.ID, "0000", contentSHA, false); err == nil {
		t.Fatal("expected mismatched packageSha256 to fail")
	}
	if _, err := manager.InstallVerified(packagePath, manifest.ID, pkgSHA, "0000", false); err == nil {
		t.Fatal("expected mismatched contentSha256 to fail")
	}
	installed, err := manager.InstallVerified(packagePath, manifest.ID, pkgSHA, contentSHA, false)
	if err != nil {
		t.Fatal(err)
	}
	if installed.Manifest.ID != manifest.ID {
		t.Fatalf("unexpected installed manifest: %#v", installed.Manifest)
	}
}

func TestManagerListVerificationAndRevocation(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	roots := []TrustRoot{{
		KeyID:        "test-key",
		Owner:        "Eaxum",
		PublicKeyB64: base64.StdEncoding.EncodeToString(publicKey),
	}}

	manifest := validTestManifest()
	packagePath := createTestPackage(t, map[string]string{
		manifestFileName:    marshalTestManifest(t, manifest),
		manifest.Entrypoint: `clustta.register({});`,
	})
	pkgSHA, err := FileSHA256(packagePath)
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	manager, err := NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	manager.trustRoots = roots

	installed, err := manager.Install(packagePath)
	if err != nil {
		t.Fatal(err)
	}
	contentSHA, err := ContentSHA256(installed.Path)
	if err != nil {
		t.Fatal(err)
	}

	writeCachedRegistry := func(status, reason string, signed bool) {
		doc := RegistryDocument{
			SchemaVersion: 1,
			GeneratedAt:   "2026-12-09T12:00:00Z",
			Extensions: []RegistryExtension{{
				ID:        manifest.ID,
				Name:      manifest.Name,
				Publisher: RegistryPublisher{ID: "eaxum", Name: "Eaxum"},
				Versions: []RegistryVersion{{
					Version:               manifest.Version,
					MinimumClusttaVersion: manifest.MinimumClusttaVersion,
					DownloadURL:           "https://example.com/ext.clx",
					PackageSHA256:         pkgSHA,
					ContentSHA256:         contentSHA,
					PublishedAt:           "2026-12-09T12:00:00Z",
					Status:                status,
					Reason:                reason,
				}},
			}},
		}
		payload, marshalErr := json.Marshal(doc)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		if err := os.WriteFile(filepath.Join(root, catalogCacheFileName), payload, 0o600); err != nil {
			t.Fatal(err)
		}
		sigPath := filepath.Join(root, catalogCacheSigFileName)
		if signed {
			sig := signTestPayload(t, privateKey, "test-key", payload)
			if err := os.WriteFile(sigPath, sig, 0o600); err != nil {
				t.Fatal(err)
			}
		} else {
			_ = os.Remove(sigPath)
		}
	}

	// Unsigned cached registry must not grant verified status.
	writeCachedRegistry(VersionStatusActive, "", false)
	items, err := manager.List()
	if err != nil || len(items) != 1 || items[0].Verified {
		t.Fatalf("expected unverified extension for unsigned registry, got %#v (err=%v)", items, err)
	}

	// Signed cached registry grants verified status.
	writeCachedRegistry(VersionStatusActive, "", true)
	items, err = manager.List()
	if err != nil || len(items) != 1 || !items[0].Verified || items[0].Revoked {
		t.Fatalf("expected verified extension, got %#v (err=%v)", items, err)
	}

	// Revoked signed entry clears verified and sets revoked state.
	writeCachedRegistry(VersionStatusRevoked, "Security fix available", true)
	items, err = manager.List()
	if err != nil || len(items) != 1 || items[0].Verified || !items[0].Revoked || items[0].RevokeReason != "Security fix available" {
		t.Fatalf("expected revoked state, got %#v (err=%v)", items, err)
	}

	// Tampered local file clears verified status even with active signed registry.
	writeCachedRegistry(VersionStatusActive, "", true)
	if err := os.WriteFile(filepath.Join(installed.Path, manifest.Entrypoint), []byte(`clustta.register({tampered:true});`), 0o600); err != nil {
		t.Fatal(err)
	}
	items, err = manager.List()
	if err != nil || len(items) != 1 || items[0].Verified {
		t.Fatalf("expected tampered extension to be unverified, got %#v (err=%v)", items, err)
	}
}

func signTestPayload(t *testing.T, privateKey ed25519.PrivateKey, keyID string, payload []byte) []byte {
	t.Helper()
	digest := sha256.Sum256(payload)
	sig := ed25519.Sign(privateKey, payload)
	envelope := RegistrySignature{
		SchemaVersion: signatureSchemaVersion,
		Algorithm:     signatureAlgorithmEd25519,
		KeyID:         keyID,
		SignedAt:      "2026-12-09T12:00:00Z",
		PayloadSHA256: hex.EncodeToString(digest[:]),
		Signature:     base64.StdEncoding.EncodeToString(sig),
	}
	encoded, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}
