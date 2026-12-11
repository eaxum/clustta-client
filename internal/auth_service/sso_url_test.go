package auth_service

import "testing"

func TestNormalizeBrowserAuthHost(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "rewrites 0.0.0.0 with port",
			input:    "http://0.0.0.0:7774",
			expected: "http://127.0.0.1:7774",
		},
		{
			name:     "rewrites ipv6 unspecified with port",
			input:    "http://[::]:7774",
			expected: "http://127.0.0.1:7774",
		},
		{
			name:     "strips trailing slash and rewrites 0.0.0.0",
			input:    "http://0.0.0.0:7774/",
			expected: "http://127.0.0.1:7774",
		},
		{
			name:     "preserves 127.0.0.1",
			input:    "http://127.0.0.1:7774",
			expected: "http://127.0.0.1:7774",
		},
		{
			name:     "preserves public https studio url",
			input:    "https://studio.example.com/",
			expected: "https://studio.example.com",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeBrowserAuthHost(tc.input)
			if got != tc.expected {
				t.Fatalf("normalizeBrowserAuthHost(%q) = %q, want %q", tc.input, got, tc.expected)
			}
		})
	}
}
