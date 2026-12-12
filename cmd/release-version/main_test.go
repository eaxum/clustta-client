package main

import (
	"strings"
	"testing"
)

func TestParseReleaseVersion(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		version        string
		packageVersion string
	}{
		{name: "stable", input: "0.4.42", version: "0.4.42", packageVersion: "0.4.42"},
		{name: "prefixed", input: "v0.4.42", version: "0.4.42", packageVersion: "0.4.42"},
		{name: "prerelease", input: "0.4.42-beta.1", version: "0.4.42-beta.1", packageVersion: "0.4.42"},
		{name: "trimmed", input: " v0.4.42-rc.2 ", version: "0.4.42-rc.2", packageVersion: "0.4.42"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			version, packageVersion, err := parseReleaseVersion(test.input)
			if err != nil {
				t.Fatalf("parse version: %v", err)
			}
			if version != test.version {
				t.Fatalf("expected version %q, got %q", test.version, version)
			}
			if packageVersion != test.packageVersion {
				t.Fatalf("expected package version %q, got %q", test.packageVersion, packageVersion)
			}
		})
	}
}

func TestParseReleaseVersionRejectsInvalidValues(t *testing.T) {
	invalidVersions := []string{"", "0.4", "0.4.42-", "0.4.42-beta..1", "0.4.42+build.1"}

	for _, version := range invalidVersions {
		t.Run(version, func(t *testing.T) {
			if _, _, err := parseReleaseVersion(version); err == nil {
				t.Fatalf("expected %q to be rejected", version)
			}
		})
	}
}

func TestPlatformVersionsUseNumericPackageVersion(t *testing.T) {
	_, packageVersion, err := parseReleaseVersion("0.4.42-beta.1")
	if err != nil {
		t.Fatalf("parse version: %v", err)
	}
	version, err := macOSBundleVersion("", packageVersion)
	if err != nil {
		t.Fatalf("macOS bundle version: %v", err)
	}
	if version != "0.4.42" {
		t.Fatalf("expected macOS version %q, got %q", "0.4.42", version)
	}
	if version := msixPackageVersion(packageVersion); version != "0.4.42.0" {
		t.Fatalf("expected MSIX version %q, got %q", "0.4.42.0", version)
	}
}

func TestMacOSBundleVersionAcceptsBuildNumber(t *testing.T) {
	version, err := macOSBundleVersion("1042", "0.4.42")
	if err != nil {
		t.Fatalf("macOS bundle version: %v", err)
	}
	if version != "1042" {
		t.Fatalf("expected build version %q, got %q", "1042", version)
	}
}

func TestMacOSBundleVersionRejectsInvalidBuildNumber(t *testing.T) {
	if _, err := macOSBundleVersion("0.4.42-beta.1", "0.4.42"); err == nil {
		t.Fatal("expected invalid macOS build number to be rejected")
	}
}

func TestUpsertMetainfoReleasePreservesHistory(t *testing.T) {
	input := `<releases>
  <release version="0.4.42" date="2026-11-01"></release>
  <release version="0.4.41" date="2026-10-01"></release>
</releases>`

	output, err := upsertMetainfoRelease(input, "0.4.43", "2026-12-01", "New & improved")
	if err != nil {
		t.Fatalf("upsert release: %v", err)
	}
	if !strings.Contains(output, `<release version="0.4.43" date="2026-12-01">`) {
		t.Fatal("expected new release to be inserted")
	}
	if !strings.Contains(output, "New &amp; improved") {
		t.Fatal("expected release summary to be escaped")
	}
	if !strings.Contains(output, `<release version="0.4.41" date="2026-10-01">`) {
		t.Fatal("expected historical release to remain unchanged")
	}
}

func TestUpsertMetainfoReleaseUpdatesExistingDate(t *testing.T) {
	input := `<releases><release version="0.4.43" date="2026-12-01"></release></releases>`
	output, err := upsertMetainfoRelease(input, "0.4.43", "2026-12-12", "Ignored")
	if err != nil {
		t.Fatalf("upsert release: %v", err)
	}
	if !strings.Contains(output, `date="2026-12-12"`) {
		t.Fatal("expected existing release date to be updated")
	}
	if strings.Contains(output, "Ignored") {
		t.Fatal("expected existing release body to remain unchanged")
	}
}
