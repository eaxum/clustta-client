package main

import "testing"

func TestAssociatedFileEvent(t *testing.T) {
	tests := []struct {
		name     string
		filePath string
		expected string
	}{
		{name: "project", filePath: `C:\Projects\Example.clst`, expected: openProjectFileEvent},
		{name: "extension", filePath: `C:\Downloads\Example.CLX`, expected: openExtensionFileEvent},
		{name: "unsupported", filePath: `C:\Downloads\Example.zip`, expected: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actual := associatedFileEvent(test.filePath)
			if actual != test.expected {
				t.Fatalf("associatedFileEvent(%q) = %q, expected %q", test.filePath, actual, test.expected)
			}
		})
	}
}
