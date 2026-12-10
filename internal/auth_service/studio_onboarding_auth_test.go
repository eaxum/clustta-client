package auth_service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStudioInviteAndResetClientEndpoints(t *testing.T) {
	var capturedInvitePath string
	var capturedAccept map[string]string
	var capturedForgot map[string]string
	var capturedReset map[string]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/auth/invite/tok-123":
			capturedInvitePath = r.URL.Path
			json.NewEncoder(w).Encode(StudioInviteDetails{
				ID:                "inv-1",
				Email:             "artist@example.com",
				RoleName:          "user",
				StudioName:        "Test Studio",
				ExpiresAt:         1893456000,
				LocalLoginEnabled: true,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/auth/invite/accept":
			if err := json.NewDecoder(r.Body).Decode(&capturedAccept); err != nil {
				t.Fatalf("decode accept: %v", err)
			}
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(User{
				Id:        "u-1",
				Username:  capturedAccept["username"],
				Email:     "artist@example.com",
				FirstName: capturedAccept["first_name"],
				LastName:  capturedAccept["last_name"],
			})
		case r.Method == http.MethodPost && r.URL.Path == "/auth/forgot-password":
			if err := json.NewDecoder(r.Body).Decode(&capturedForgot); err != nil {
				t.Fatalf("decode forgot: %v", err)
			}
			json.NewEncoder(w).Encode(map[string]string{"message": "ok"})
		case r.Method == http.MethodPost && r.URL.Path == "/auth/reset-password":
			if err := json.NewDecoder(r.Body).Decode(&capturedReset); err != nil {
				t.Fatalf("decode reset: %v", err)
			}
			json.NewEncoder(w).Encode(map[string]string{"message": "ok"})
		default:
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	details, err := GetStudioInvite(srv.URL, "clustta://invite?server=https%3A%2F%2Fstudio.example.com&token=tok-123&studio=Test+Studio")
	if err != nil {
		t.Fatalf("GetStudioInvite failed: %v", err)
	}
	if capturedInvitePath != "/auth/invite/tok-123" || details.Email != "artist@example.com" {
		t.Fatalf("unexpected invite details: path=%q details=%+v", capturedInvitePath, details)
	}

	user, err := AcceptStudioInvite(srv.URL, "clustta://invite?server=https%3A%2F%2Fstudio.example.com&token=tok-123", "Test", "Artist", "tartist", "Secret123!", "Secret123!")
	if err != nil {
		t.Fatalf("AcceptStudioInvite failed: %v", err)
	}
	if capturedAccept["token"] != "tok-123" || user.Username != "tartist" {
		t.Fatalf("unexpected accept result: payload=%+v user=%+v", capturedAccept, user)
	}

	if err := RequestStudioPasswordReset(srv.URL, "artist@example.com"); err != nil {
		t.Fatalf("RequestStudioPasswordReset failed: %v", err)
	}
	if capturedForgot["email"] != "artist@example.com" {
		t.Fatalf("unexpected forgot payload: %+v", capturedForgot)
	}

	if err := CompleteStudioPasswordReset(srv.URL, "clustta://reset-password?server=https%3A%2F%2Fstudio.example.com&token=rst-456", "NewSecret123!", "NewSecret123!"); err != nil {
		t.Fatalf("CompleteStudioPasswordReset failed: %v", err)
	}
	if capturedReset["token"] != "rst-456" || capturedReset["new_password"] != "NewSecret123!" {
		t.Fatalf("unexpected reset payload: %+v", capturedReset)
	}
}
