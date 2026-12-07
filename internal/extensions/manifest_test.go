package extensions

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManifestRejectsUnsafeEntrypoint(t *testing.T) {
	manifest := validTestManifest()
	manifest.Entrypoint = "../main.js"
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseManifest(data); err == nil {
		t.Fatal("expected unsafe entrypoint to fail")
	}
}

func TestManifestRejectsMissingMapping(t *testing.T) {
	manifest := validTestManifest()
	manifest.Mapping = nil
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseManifest(data); err == nil {
		t.Fatal("expected missing mapping to fail")
	}
}

func TestManifestRejectsUnknownDefaultPreset(t *testing.T) {
	manifest := validTestManifest()
	manifest.Mapping.DefaultPreset = "missing-preset"
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseManifest(data); err == nil {
		t.Fatal("expected unknown defaultPreset to fail")
	}
}

func TestManifestRejectsInvalidPlaceholderKey(t *testing.T) {
	manifest := validTestManifest()
	manifest.Mapping.Placeholders[0].Key = "Asset"
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseManifest(data); err == nil {
		t.Fatal("expected invalid placeholder key to fail")
	}
}

func TestManifestAcceptsOIDCAuthentication(t *testing.T) {
	manifest := validTestManifest()
	manifest.Authentication = AuthenticationSpec{
		Type:                "oidc",
		APIURL:              "https://api.example.com",
		Issuer:              "https://identity.example.com",
		DevelopmentAPIURL:   "https://dev-api.example.com",
		DevelopmentIssuer:   "https://dev-identity.example.com",
		DevelopmentResource: "https://dev-api.example.com/external",
		ClientID:            "clustta-desktop",
		Scopes:              []string{"openid", "profile"},
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseManifest(data); err != nil {
		t.Fatalf("expected valid OIDC manifest: %v", err)
	}
}

func TestManifestRejectsIncompleteOIDCDevelopmentEnvironment(t *testing.T) {
	manifest := validTestManifest()
	manifest.Authentication = AuthenticationSpec{
		Type:              "oidc",
		APIURL:            "https://api.example.com",
		Issuer:            "https://identity.example.com",
		DevelopmentAPIURL: "https://dev-api.example.com",
		ClientID:          "clustta-desktop",
		Scopes:            []string{"openid", "profile"},
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseManifest(data); err == nil {
		t.Fatal("expected incomplete OIDC development environment to fail")
	}
}

func TestAuthenticationForDevelopmentEnvironment(t *testing.T) {
	spec := AuthenticationSpec{
		APIURL:              "https://api.example.com",
		Issuer:              "https://identity.example.com",
		DevelopmentAPIURL:   "https://dev-api.example.com",
		DevelopmentIssuer:   "https://dev-identity.example.com",
		DevelopmentResource: "https://dev-api.example.com/external",
	}
	authentication, err := authenticationForEnvironment(spec, "development")
	if err != nil {
		t.Fatal(err)
	}
	if authentication.APIURL != spec.DevelopmentAPIURL {
		t.Fatalf("unexpected development API URL: %s", authentication.APIURL)
	}
	if authentication.Issuer != spec.DevelopmentIssuer {
		t.Fatalf("unexpected development issuer: %s", authentication.Issuer)
	}
	if authentication.Resource != spec.DevelopmentResource {
		t.Fatalf("unexpected development resource: %s", authentication.Resource)
	}
}

func TestManifestRejectsOIDCWithoutOpenIDScope(t *testing.T) {
	manifest := validTestManifest()
	manifest.Authentication = AuthenticationSpec{
		Type:     "oidc",
		Issuer:   "https://identity.example.com",
		ClientID: "clustta-desktop",
		Scopes:   []string{"profile"},
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseManifest(data); err == nil {
		t.Fatal("expected OIDC manifest without openid scope to fail")
	}
}

func TestValidateOIDCEndpointRejectsInsecureURL(t *testing.T) {
	if err := validateOIDCEndpoint("http://identity.example.com/token"); err == nil {
		t.Fatal("expected insecure OIDC endpoint to fail")
	}
	if err := validateOIDCEndpoint("https://identity.example.com/token"); err != nil {
		t.Fatalf("expected HTTPS OIDC endpoint to pass: %v", err)
	}
}

func TestManagerInstallsDisabledPackage(t *testing.T) {
	packagePath := createTestPackage(t, map[string]string{
		manifestFileName: marshalTestManifest(t, validTestManifest()),
		"main.js":        `clustta.register({ ping: function () { return "pong"; } });`,
	})
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	installed, err := manager.Install(packagePath)
	if err != nil {
		t.Fatal(err)
	}
	if installed.Enabled {
		t.Fatalf("new development extension must be disabled: %+v", installed)
	}
	if installed.Manifest.ID != "test.extension" {
		t.Fatalf("unexpected extension: %+v", installed.Manifest)
	}
	if err := manager.SetEnabled(installed.Manifest.ID, true); err != nil {
		t.Fatal(err)
	}
	items, err := manager.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || !items[0].Enabled {
		t.Fatalf("expected enabled extension: %+v", items)
	}
}

func TestManagerResolvesPackagedIcon(t *testing.T) {
	manifest := validTestManifest()
	manifest.Icon = "assets/icon.svg"
	packagePath := createTestPackage(t, map[string]string{
		manifestFileName:  marshalTestManifest(t, manifest),
		"main.js":         `clustta.register({});`,
		"assets/icon.svg": `<svg xmlns="http://www.w3.org/2000/svg"/>`,
	})
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	installed, err := manager.Install(packagePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(installed.Icon, "data:image/svg+xml;base64,") {
		t.Fatalf("expected packaged icon data URL, got %q", installed.Icon)
	}
}

func TestManagerRejectsMissingPackagedIcon(t *testing.T) {
	manifest := validTestManifest()
	manifest.Icon = "assets/icon.svg"
	packagePath := createTestPackage(t, map[string]string{
		manifestFileName: marshalTestManifest(t, manifest),
		"main.js":        `clustta.register({});`,
	})
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Install(packagePath); err == nil {
		t.Fatal("expected package without its declared icon to fail")
	}
}

func TestManagerRejectsArchiveTraversal(t *testing.T) {
	packagePath := createTestPackage(t, map[string]string{
		manifestFileName: marshalTestManifest(t, validTestManifest()),
		"../outside.js":  "invalid",
		"main.js":        `clustta.register({});`,
	})
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Install(packagePath); err == nil {
		t.Fatal("expected archive traversal to fail")
	}
}

func TestManagerUpdatesRollsBackAndUninstalls(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	firstManifest := validTestManifest()
	firstPackage := createTestPackage(t, map[string]string{
		manifestFileName: marshalTestManifest(t, firstManifest),
		"main.js":        `clustta.register({ getProjects: function () { return []; } });`,
	})
	if _, err := manager.Install(firstPackage); err != nil {
		t.Fatal(err)
	}
	if err := manager.SetEnabled(firstManifest.ID, true); err != nil {
		t.Fatal(err)
	}

	secondManifest := firstManifest
	secondManifest.Version = "1.1.0"
	secondPackage := createTestPackage(t, map[string]string{
		manifestFileName: marshalTestManifest(t, secondManifest),
		"main.js":        `clustta.register({ getProjects: function () { return []; } });`,
	})
	updated, err := manager.Install(secondPackage)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.Enabled || updated.Manifest.Version != secondManifest.Version {
		t.Fatalf("expected enabled update to become active: %+v", updated)
	}
	if err := manager.SetActiveVersion(firstManifest.ID, firstManifest.Version); err != nil {
		t.Fatal(err)
	}
	items, err := manager.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Manifest.Version != firstManifest.Version {
		t.Fatalf("expected rollback to first version: %+v", items)
	}
	if err := manager.Uninstall(firstManifest.ID); err == nil {
		t.Fatal("expected enabled extension uninstall to fail")
	}
	if err := manager.SetEnabled(firstManifest.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := manager.Uninstall(firstManifest.ID); err != nil {
		t.Fatal(err)
	}
	items, err = manager.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("expected extension removal: %+v", items)
	}
}

func TestManagerReinstallsSameVersionAndPreservesEnabledState(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	manifest := validTestManifest()
	firstPackage := createTestPackage(t, map[string]string{
		manifestFileName: marshalTestManifest(t, manifest),
		"main.js":        `clustta.register({ getProjects: function () { return ["first"]; } });`,
	})
	if _, err := manager.Install(firstPackage); err != nil {
		t.Fatal(err)
	}
	if err := manager.SetEnabled(manifest.ID, true); err != nil {
		t.Fatal(err)
	}
	secondPackage := createTestPackage(t, map[string]string{
		manifestFileName: marshalTestManifest(t, manifest),
		"main.js":        `clustta.register({ getProjects: function () { return ["replacement"]; } });`,
	})
	reinstalled, err := manager.InstallOrReplace(secondPackage, manifest.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reinstalled.Enabled {
		t.Fatal("expected reinstall to preserve enabled state")
	}
	entrypoint, err := os.ReadFile(filepath.Join(reinstalled.Path, manifest.Entrypoint))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(entrypoint), "replacement") {
		t.Fatalf("expected replacement entrypoint, got %s", entrypoint)
	}
}

func TestManagerListIncludesInvalidExtensionWithValidationError(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	manifest := validTestManifest()
	pkg := createTestPackage(t, map[string]string{
		manifestFileName: marshalTestManifest(t, manifest),
		"main.js":        `clustta.register({});`,
	})
	installed, err := manager.Install(pkg)
	if err != nil {
		t.Fatal(err)
	}

	// Corrupt installed manifest.json by removing the mandatory mapping block.
	brokenManifest := `{"schemaVersion":1,"id":"test.extension","name":"Test Extension","version":"1.0.0","minimumClusttaVersion":"0.5.0","entrypoint":"main.js","integrationApiVersion":1,"capabilities":["projects.read"],"networkHosts":["$apiUrl"],"authentication":{"type":"none"}}`
	if err := os.WriteFile(filepath.Join(installed.Path, manifestFileName), []byte(brokenManifest), 0o600); err != nil {
		t.Fatal(err)
	}

	items, err := manager.List()
	if err != nil {
		t.Fatalf("expected List() to include invalid extensions without failing: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 extension, got %d", len(items))
	}
	if items[0].Manifest.ID != manifest.ID || items[0].Manifest.Name != manifest.Name {
		t.Fatalf("expected preserved extension identity, got %+v", items[0].Manifest)
	}
	if items[0].Enabled {
		t.Fatal("expected invalid extension to be disabled")
	}
	if !strings.Contains(items[0].ValidationError, "mapping") {
		t.Fatalf("expected validation error mentioning mapping, got %q", items[0].ValidationError)
	}
}

func TestRuntimeInvokesRegisteredHandler(t *testing.T) {
	extensionPath := t.TempDir()
	manifest := validTestManifest()
	if err := os.WriteFile(filepath.Join(extensionPath, manifestFileName), []byte(marshalTestManifest(t, manifest)), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `clustta.register({ getProjects: function (input) { return [{ id: input.id, name: "Demo" }]; } });`
	if err := os.WriteFile(filepath.Join(extensionPath, "main.js"), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime, err := NewRuntime(extensionPath, BrokerConfig{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := runtime.Invoke("getProjects", json.RawMessage(`{"id":"project-id"}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(result) != `[{"id":"project-id","name":"Demo"}]` {
		t.Fatalf("unexpected result: %s", result)
	}
}

func TestRuntimeRejectsMethodWithoutCapability(t *testing.T) {
	extensionPath := createTestExtension(t, validTestManifest(), `
		clustta.register({
			updateAssetStatus: function () { return {}; }
		});
	`)
	runtime, err := NewRuntime(extensionPath, BrokerConfig{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = runtime.Invoke("updateAssetStatus", json.RawMessage(`{}`))
	if err == nil || !strings.Contains(err.Error(), "task.status.write") {
		t.Fatalf("expected capability error, got %v", err)
	}
}

func TestRuntimeRejectsRedirectOutsideNetworkAllowlist(t *testing.T) {
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.WriteHeader(http.StatusOK)
	}))
	defer redirectTarget.Close()
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Location", redirectTarget.URL)
		response.WriteHeader(http.StatusFound)
	}))
	defer server.Close()

	extensionPath := createTestExtension(t, validTestManifest(), `
		clustta.register({
			getProjects: function () {
				clustta.http({ method: "GET", path: "/redirect" });
				return [];
			}
		});
	`)
	runtime, err := NewRuntime(extensionPath, BrokerConfig{APIURL: server.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = runtime.Invoke("getProjects", json.RawMessage(`{}`))
	if err == nil || !strings.Contains(err.Error(), "redirect host is not allowed") {
		t.Fatalf("expected redirect allowlist error, got %v", err)
	}
}

func TestRuntimeUploadIncludesDeclaredMultipartFields(t *testing.T) {
	received := make(chan map[string]string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if err := request.ParseMultipartForm(1 << 20); err != nil {
			http.Error(response, err.Error(), http.StatusBadRequest)
			return
		}
		file, _, err := request.FormFile("file")
		if err != nil {
			http.Error(response, err.Error(), http.StatusBadRequest)
			return
		}
		file.Close()
		received <- map[string]string{
			"comment": request.FormValue("comment"),
			"status":  request.FormValue("statusId"),
		}
		response.Header().Set("Content-Type", "application/json")
		_, _ = response.Write([]byte(`{"data":{"id":"submission"}}`))
	}))
	defer server.Close()

	manifest := validTestManifest()
	manifest.Capabilities = append(manifest.Capabilities, "preview.upload")
	extensionPath := createTestExtension(t, manifest, `
		clustta.register({
			uploadPreview: function (input) {
				clustta.upload({
					method: "POST",
					path: "/submission",
					filePath: input.filePath,
					fields: { comment: "Ready", statusId: "review" }
				});
			}
		});
	`)
	filePath := filepath.Join(t.TempDir(), "preview.txt")
	if err := os.WriteFile(filePath, []byte("preview"), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime, err := NewRuntime(extensionPath, BrokerConfig{
		APIURL:       server.URL,
		AllowedFiles: []string{filePath},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	params, err := json.Marshal(map[string]string{"filePath": filePath})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.Invoke("uploadPreview", params); err != nil {
		t.Fatal(err)
	}
	fields := <-received
	if fields["comment"] != "Ready" || fields["status"] != "review" {
		t.Fatalf("unexpected multipart fields: %#v", fields)
	}
}

func TestRuntimeUploadsToDelegatedURLWithoutAuthorization(t *testing.T) {
	receivedAuthorization := make(chan string, 1)
	storage := httptest.NewTLSServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		receivedAuthorization <- request.Header.Get("Authorization")
		response.WriteHeader(http.StatusOK)
	}))
	defer storage.Close()

	api := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Content-Type", "application/json")
		_, _ = response.Write([]byte(`{"data":{"url":"` + storage.URL + `"}}`))
	}))
	defer api.Close()

	manifest := validTestManifest()
	manifest.Capabilities = append(manifest.Capabilities, "preview.upload")
	extensionPath := createTestExtension(t, manifest, `
		clustta.register({
			uploadPreview: function (input) {
				var result = clustta.http({ method: "GET", path: "/presign" });
				clustta.uploadRaw({
					method: "PUT",
					path: result.body.data.url,
					filePath: input.filePath,
					skipAuthentication: true
				});
			}
		});
	`)
	filePath := filepath.Join(t.TempDir(), "preview.mp4")
	if err := os.WriteFile(filePath, []byte("preview"), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime, err := NewRuntime(extensionPath, BrokerConfig{
		APIURL:       api.URL,
		AccessToken:  "secret-token",
		AllowedFiles: []string{filePath},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	runtime.broker.client = storage.Client()
	params, err := json.Marshal(map[string]string{"filePath": filePath})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.Invoke("uploadPreview", params); err != nil {
		t.Fatal(err)
	}
	if authorization := <-receivedAuthorization; authorization != "" {
		t.Fatalf("expected delegated upload without authorization, got %q", authorization)
	}
}

func TestRunHostReturnsInvocationResult(t *testing.T) {
	extensionPath := createTestExtension(t, validTestManifest(), `
		clustta.register({
			getProjects: function (input) { return [{ id: input.id, name: "Demo" }]; }
		});
	`)
	request := HostRequest{
		ExtensionPath: extensionPath,
		Method:        "getProjects",
		Params:        json.RawMessage(`{"id":"project-id"}`),
	}
	input, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	output := &bytes.Buffer{}
	if err := RunHost(bytes.NewReader(input), output); err != nil {
		t.Fatal(err)
	}
	message := HostMessage{}
	if err := json.Unmarshal(output.Bytes(), &message); err != nil {
		t.Fatal(err)
	}
	if message.Type != "result" || string(message.Result) != `[{"id":"project-id","name":"Demo"}]` {
		t.Fatalf("unexpected host result: %+v", message)
	}
}

func validTestManifest() Manifest {
	return Manifest{
		SchemaVersion:         ManifestSchemaVersion,
		ID:                    "test.extension",
		Name:                  "Test Extension",
		Version:               "1.0.0",
		MinimumClusttaVersion: "0.5.0",
		Entrypoint:            "main.js",
		IntegrationAPIVersion: IntegrationAPIVersion,
		Capabilities:          []string{"projects.read"},
		NetworkHosts:          []string{"$apiUrl"},
		Authentication: AuthenticationSpec{
			Type: "none",
		},
		Mapping: &MappingSpec{
			DefaultPreset: "default",
			DefaultStyle:  "lowercase",
			Presets: []MappingPresetSpec{
				{
					ID:   "default",
					Name: "Default",
					Templates: []MappingTemplateSpec{
						{
							ID:         "asset",
							Name:       "Assets",
							Icon:       "package",
							EntityType: "asset",
							Template:   "Assets/<Asset>/<OutputName><TemplateExtension>",
						},
					},
				},
			},
			Placeholders: []MappingPlaceholderSpec{
				{Key: "<Asset>", Label: "Asset", Icon: "cube", EntityType: "asset", Sample: "hero"},
				{Key: "<OutputName>", Label: "OutputName", Icon: "file-name", Sample: "hero-modeling"},
				{Key: "<TemplateExtension>", Label: "TemplateExtension", Icon: "extension", Sample: ".ext"},
			},
			Capabilities: MappingCapabilitiesSpec{
				DirectoryMapping: true,
				TaskOutputs:      true,
				StatusMapping:    true,
				AssetTemplates:   true,
			},
		},
	}
}

func marshalTestManifest(t *testing.T, manifest Manifest) string {
	t.Helper()
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func createTestExtension(t *testing.T, manifest Manifest, script string) string {
	t.Helper()
	extensionPath := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(extensionPath, manifestFileName),
		[]byte(marshalTestManifest(t, manifest)),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extensionPath, manifest.Entrypoint), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	return extensionPath
}

func createTestPackage(t *testing.T, files map[string]string) string {
	t.Helper()
	packagePath := filepath.Join(t.TempDir(), "extension.clx")
	file, err := os.Create(packagePath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, content := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return packagePath
}
