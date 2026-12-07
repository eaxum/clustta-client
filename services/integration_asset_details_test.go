package services

import (
	"testing"

	"clustta/internal/repository/models"
)

func TestSanitizeExternalURL(t *testing.T) {
	tests := []struct {
		name     string
		rawURL   string
		expected string
	}{
		{
			name:     "valid https url",
			rawURL:   " https://kitsu.example.com/productions/p1/shots/s1 ",
			expected: "https://kitsu.example.com/productions/p1/shots/s1",
		},
		{
			name:     "valid http url",
			rawURL:   "http://localhost:8080/tasks/1",
			expected: "http://localhost:8080/tasks/1",
		},
		{
			name:     "rejects file scheme",
			rawURL:   "file:///tmp/kitsu",
			expected: "",
		},
		{
			name:     "rejects malformed url",
			rawURL:   "not-a-url",
			expected: "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if actual := sanitizeExternalURL(test.rawURL); actual != test.expected {
				t.Fatalf("expected %q, got %q", test.expected, actual)
			}
		})
	}
}

func TestSelectAssetMappingForType(t *testing.T) {
	mappings := []models.IntegrationAssetMapping{
		{ExternalId: "modeling-task", ExternalType: "Modeling"},
		{ExternalId: "rigging-task", ExternalType: "Rigging"},
	}

	mapping, err := selectAssetMappingForType(mappings, " rigging ")
	if err != nil {
		t.Fatalf("expected matching mapping, got error: %v", err)
	}
	if mapping.ExternalId != "rigging-task" {
		t.Fatalf("expected rigging mapping, got %q", mapping.ExternalId)
	}

	if _, err := selectAssetMappingForType(mappings, "lighting"); err == nil {
		t.Fatal("expected no mapping for an unmatched asset type")
	}
}

func TestSelectAssetMappingForTypeKeepsSingleMapping(t *testing.T) {
	mappings := []models.IntegrationAssetMapping{
		{ExternalId: "animation-task", ExternalType: "Animation"},
	}

	mapping, err := selectAssetMappingForType(mappings, "lighting")
	if err != nil {
		t.Fatalf("expected the single mapping, got error: %v", err)
	}
	if mapping.ExternalId != "animation-task" {
		t.Fatalf("expected the single mapping, got %q", mapping.ExternalId)
	}
}
