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

func TestSingleInstanceWindowNames(t *testing.T) {
	className, windowName := singleInstanceWindowNames(singleInstanceUniqueID)
	expectedClass := "wails-app-com.clustta.clustta.single-instance-sic"
	expectedWindow := "wails-app-com.clustta.clustta.single-instance-siw"
	if className != expectedClass || windowName != expectedWindow {
		t.Fatalf("got (%q, %q), expected (%q, %q)", className, windowName, expectedClass, expectedWindow)
	}
}
