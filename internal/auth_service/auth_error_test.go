package auth_service

import (
	"net/http"
	"testing"
)

func TestParseAuthErrorMessage(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		statusCode int
		want       string
	}{
		{
			name:       "json message field",
			body:       `{"message":"Invalid credentials"}`,
			statusCode: http.StatusUnauthorized,
			want:       "Invalid credentials",
		},
		{
			name:       "json error field",
			body:       `{"error":"Account disabled"}`,
			statusCode: http.StatusForbidden,
			want:       "Account disabled",
		},
		{
			name:       "json detail field",
			body:       `{"detail":"Too many attempts"}`,
			statusCode: http.StatusTooManyRequests,
			want:       "Too many attempts",
		},
		{
			name:       "plain text body",
			body:       "  Server unavailable  ",
			statusCode: http.StatusServiceUnavailable,
			want:       "Server unavailable",
		},
		{
			name:       "empty body falls back to status text",
			body:       "",
			statusCode: http.StatusUnauthorized,
			want:       "Unauthorized",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseAuthErrorMessage([]byte(tc.body), tc.statusCode)
			if got != tc.want {
				t.Fatalf("parseAuthErrorMessage(%q, %d) = %q, want %q", tc.body, tc.statusCode, got, tc.want)
			}
		})
	}
}
