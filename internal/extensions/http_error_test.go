package extensions

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func invokeFailingRequest(t *testing.T, status int, body string) error {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Content-Type", "application/json")
		response.WriteHeader(status)
		_, _ = response.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	extensionPath := createTestExtension(t, validTestManifest(), `
		clustta.register({
			getProjects: function () {
				clustta.http({ method: "GET", path: "/projects" });
				return [];
			}
		});
	`)
	runtime, err := NewRuntime(extensionPath, BrokerConfig{APIURL: server.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = runtime.Invoke("getProjects", []byte(`{}`))
	return err
}

func TestHTTPErrorIncludesResponseBody(t *testing.T) {
	err := invokeFailingRequest(t, http.StatusBadRequest, "{\n  \"message\": \"revision 3 already exists\"\n}\n")
	if err == nil {
		t.Fatal("expected an error")
	}
	want := `extension HTTP request returned status 400: { "message": "revision 3 already exists" }`
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error %q does not contain %q", err.Error(), want)
	}
}

func TestHTTPErrorOmitsEmptyBody(t *testing.T) {
	err := invokeFailingRequest(t, http.StatusInternalServerError, " \n")
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "status 500:") {
		t.Fatalf("expected no body suffix, got %q", err.Error())
	}
	if !strings.Contains(err.Error(), "status 500") {
		t.Fatalf("expected status in error, got %q", err.Error())
	}
}

func TestHTTPErrorTruncatesLongBody(t *testing.T) {
	err := invokeFailingRequest(t, http.StatusBadRequest, strings.Repeat("x", 5000))
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), strings.Repeat("x", maxErrorBodyBytes)+"…") {
		t.Fatalf("expected truncated body with ellipsis, got %q", err.Error())
	}
	if strings.Contains(err.Error(), strings.Repeat("x", maxErrorBodyBytes+1)) {
		t.Fatalf("body was not truncated: %d bytes", len(err.Error()))
	}
}

func TestSummarizeErrorBodyIsRuneSafe(t *testing.T) {
	// 3-byte runes: the 500-byte limit falls inside a rune.
	summary := summarizeErrorBody([]byte(strings.Repeat("€", 400)))
	if !utf8.ValidString(summary) {
		t.Fatalf("summary is not valid UTF-8: %q", summary)
	}
	if !strings.HasSuffix(summary, "…") || len(summary) > maxErrorBodyBytes+len("…") {
		t.Fatalf("unexpected summary length %d", len(summary))
	}
	if got := summarizeErrorBody([]byte("short")); got != "short" {
		t.Fatalf("unexpected summary %q", got)
	}
}

func TestHTTPErrorOmitsBodyForDelegatedURL(t *testing.T) {
	storage := httptest.NewTLSServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.WriteHeader(http.StatusForbidden)
		_, _ = response.Write([]byte(`<Error><Code>SignatureDoesNotMatch</Code><AWSAccessKeyId>AKIAEXAMPLE</AWSAccessKeyId></Error>`))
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
	runtime, err := NewRuntime(extensionPath, BrokerConfig{APIURL: api.URL, AllowedFiles: []string{filePath}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	runtime.broker.client = storage.Client()
	params, err := json.Marshal(map[string]string{"filePath": filePath})
	if err != nil {
		t.Fatal(err)
	}
	_, err = runtime.Invoke("uploadPreview", params)
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "status 403") {
		t.Fatalf("expected status in error, got %q", err.Error())
	}
	if strings.Contains(err.Error(), "AKIAEXAMPLE") || strings.Contains(err.Error(), "SignatureDoesNotMatch") {
		t.Fatalf("delegated response body leaked into error: %q", err.Error())
	}
}
