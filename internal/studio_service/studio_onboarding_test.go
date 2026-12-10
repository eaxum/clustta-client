package studio_service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetStudioInfoParsesMailCapability(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/studio-info" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"id":           "private-studio",
			"name":         "Private Studio",
			"hosting_mode": "private",
			"capabilities": map[string]any{
				"mail": map[string]any{"configured": true},
			},
		})
	}))
	defer srv.Close()

	info, err := GetStudioInfo(srv.URL)
	if err != nil {
		t.Fatalf("GetStudioInfo failed: %v", err)
	}
	if !info.Capabilities.Mail.Configured {
		t.Fatal("expected capabilities.mail.configured to be true")
	}
}

func TestParseStudioErrorMessage(t *testing.T) {
	err := parseStudioErrorMessage([]byte(`{"error":"Mail settings are managed by environment variables"}`), http.StatusConflict)
	if err.Error() != "Mail settings are managed by environment variables" {
		t.Fatalf("unexpected error: %v", err)
	}
}
