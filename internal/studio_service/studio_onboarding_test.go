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
	if !info.Capabilities.Authentication.LocalLoginEnabled {
		t.Fatal("expected local_login_enabled to default to true when authentication capability is omitted")
	}
	if !info.Capabilities.Authentication.RegistrationEnabled {
		t.Fatal("expected registration_enabled to default to true when authentication capability is omitted")
	}
}

func TestGetStudioInfoRespectsExplicitAuthenticationCapability(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/studio-info" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"id":           "sso-studio",
			"name":         "SSO Studio",
			"hosting_mode": "private",
			"capabilities": map[string]any{
				"authentication": map[string]any{
					"local_login_enabled":  false,
					"registration_enabled": false,
					"providers": []map[string]any{
						{"id": "oidc", "slug": "oidc", "display_name": "OIDC"},
					},
				},
			},
		})
	}))
	defer srv.Close()

	info, err := GetStudioInfo(srv.URL)
	if err != nil {
		t.Fatalf("GetStudioInfo failed: %v", err)
	}
	if info.Capabilities.Authentication.LocalLoginEnabled {
		t.Fatal("expected local_login_enabled to remain false when explicitly disabled")
	}
	if info.Capabilities.Authentication.RegistrationEnabled {
		t.Fatal("expected registration_enabled to remain false when explicitly disabled")
	}
	if len(info.Capabilities.Authentication.Providers) != 1 {
		t.Fatalf("expected 1 provider, got %d", len(info.Capabilities.Authentication.Providers))
	}
}

func TestParseStudioErrorMessage(t *testing.T) {
	err := parseStudioErrorMessage([]byte(`{"error":"Mail settings are managed by environment variables"}`), http.StatusConflict)
	if err.Error() != "Mail settings are managed by environment variables" {
		t.Fatalf("unexpected error: %v", err)
	}
}
