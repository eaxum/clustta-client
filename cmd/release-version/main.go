package main

import (
	"bytes"
	"encoding/xml"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

type replacement struct {
	path    string
	pattern string
	replace string
}

const (
	versionPattern      = `[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?`
	versionInputPattern = `^v?` + versionPattern + `$`
	versionExample      = "0.4.42-beta.1"
)

var releaseVersionPattern = regexp.MustCompile(versionInputPattern)

func main() {
	versionFlag := flag.String("version", "", "release version, for example 0.4.36 or 0.4.42-beta.1")
	dateFlag := flag.String("date", time.Now().Format("2006-01-02"), "release date in YYYY-MM-DD format")
	buildFlag := flag.String("build", "", "macOS bundle build number, defaults to the numeric package version")
	summaryFlag := flag.String("summary", "", "short user-facing summary for a new AppStream release entry")
	flag.Parse()

	version, packageVersion, err := parseReleaseVersion(*versionFlag)
	if err != nil {
		fatalf("%v", err)
	}
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString(*dateFlag) {
		fatalf("date must look like 2026-07-02, got %q", *dateFlag)
	}

	plistVersion := packageVersion
	bundleBuildVersion, err := macOSBundleVersion(*buildFlag, packageVersion)
	if err != nil {
		fatalf("%v", err)
	}
	msixVersion := msixPackageVersion(packageVersion)
	dockerVersion := version
	flatpakReleaseTag := "v" + version
	flatpakTag := "v" + version + "-flatpak.1"

	updateConfigVersion(version)
	updateMetainfoRelease("build/linux/clustta.metainfo.xml", version, *dateFlag, *summaryFlag)
	updateMetainfoRelease("build/linux/flatpak/com.clustta.clustta.metainfo.xml", version, *dateFlag, *summaryFlag)

	changes := []replacement{
		{
			path:    "internal/constants/constants.go",
			pattern: `(const fallbackVersion = ")[^"]+(")`,
			replace: "${1}" + version + "${2}",
		},
		{
			path:    "build/windows/wails.exe.manifest",
			pattern: `(name="com\.clustta\.clustta" version=")[^"]+(")`,
			replace: "${1}" + packageVersion + "${2}",
		},
		{
			path:    "build/windows/info.json",
			pattern: `("file_version": ")[^"]+(")`,
			replace: "${1}" + packageVersion + "${2}",
		},
		{
			path:    "build/windows/info.json",
			pattern: `("ProductVersion": ")[^"]+(")`,
			replace: "${1}" + version + "${2}",
		},
		{
			path:    "build/windows/nsis/wails_tools.nsh",
			pattern: `(!define INFO_PRODUCTVERSION ")[^"]+(")`,
			replace: "${1}" + packageVersion + "${2}",
		},
		{
			path:    "build/windows/Taskfile.yml",
			pattern: `(?m)^(\s*APP_VERSION:\s*")[^"]+(")(\r?)$`,
			replace: "${1}" + version + "${2}${3}",
		},
		{
			path:    "build/darwin/Taskfile.yml",
			pattern: `(?m)^(\s*APP_VERSION:\s*")[^"]+(")(\r?)$`,
			replace: "${1}" + version + "${2}${3}",
		},
		{
			path:    "build/linux/Taskfile.yml",
			pattern: `(?m)^(\s*APP_VERSION:\s*")[^"]+(")(\r?)$`,
			replace: "${1}" + version + "${2}${3}",
		},
		{
			path:    "build/darwin/Info.plist",
			pattern: `(?s)(<key>CFBundleShortVersionString</key>\s*<string>)[^<]+(</string>)`,
			replace: "${1}" + plistVersion + "${2}",
		},
		{
			path:    "build/darwin/Info.plist",
			pattern: `(?s)(<key>CFBundleVersion</key>\s*<string>)[^<]+(</string>)`,
			replace: "${1}" + bundleBuildVersion + "${2}",
		},
		{
			path:    "build/darwin/Info.dev.plist",
			pattern: `(?s)(<key>CFBundleShortVersionString</key>\s*<string>)[^<]+(</string>)`,
			replace: "${1}" + plistVersion + "${2}",
		},
		{
			path:    "build/darwin/Info.dev.plist",
			pattern: `(?s)(<key>CFBundleVersion</key>\s*<string>)[^<]+(</string>)`,
			replace: "${1}" + bundleBuildVersion + "${2}",
		},
		{
			path:    "build/linux/nfpm/nfpm.yaml",
			pattern: `(?m)^(version:\s*)"?[^"\r\n]+"?(\r?)$`,
			replace: "${1}\"" + version + "\"${2}",
		},
		{
			path:    "build/linux/flatpak/com.clustta.clustta.yml",
			pattern: `(releases/download/)v` + versionPattern + `(/clustta-)` + versionPattern + `(-linux-amd64)`,
			replace: "${1}" + flatpakReleaseTag + "${2}" + version + "${3}",
		},
		{
			path:    "commands.txt",
			pattern: `(clustta/clustta:)` + versionPattern,
			replace: "${1}" + dockerVersion,
		},
		{
			path:    "Makefile",
			pattern: `make flatpak-tag VERSION=v` + versionPattern + `-flatpak\.1`,
			replace: "make flatpak-tag VERSION=" + flatpakTag,
		},
	}

	if _, err := os.Stat("Clustta_template.xml"); err == nil {
		changes = append(changes, replacement{
			path:    "Clustta_template.xml",
			pattern: `(PackageName="Eaxum\.Clustta"[^>]* Version=")[^"]+(")`,
			replace: "${1}" + msixVersion + "${2}",
		})
	} else if !os.IsNotExist(err) {
		fatalf("stat Clustta_template.xml: %v", err)
	}

	for _, change := range changes {
		apply(change)
	}

	fmt.Printf("Stamped Clustta %s metadata for %s\n", version, *dateFlag)
	fmt.Printf("Stamped macOS marketing version as %s and build as %s\n", plistVersion, bundleBuildVersion)
	fmt.Printf("Stamped MSIX package version as %s\n", msixVersion)
	fmt.Println("Note: Flatpak source URL/SHA still need updating after the Linux release binary exists.")
}

func parseReleaseVersion(value string) (string, string, error) {
	version := strings.TrimSpace(value)
	if version == "" {
		return "", "", fmt.Errorf("version is required, for example: go run ./cmd/release-version -version %s", versionExample)
	}
	if !releaseVersionPattern.MatchString(version) {
		return "", "", fmt.Errorf("version must look like 0.4.36 or %s, got %q", versionExample, version)
	}

	version = strings.TrimPrefix(version, "v")
	packageVersion := strings.SplitN(version, "-", 2)[0]
	return version, packageVersion, nil
}

func apply(change replacement) {
	input, err := os.ReadFile(change.path)
	if err != nil {
		fatalf("read %s: %v", change.path, err)
	}

	re := regexp.MustCompile(change.pattern)
	if !re.Match(input) {
		fatalf("no match while updating %s with pattern %s", change.path, change.pattern)
	}
	output := re.ReplaceAllString(string(input), change.replace)

	if err := os.WriteFile(change.path, []byte(output), 0o644); err != nil {
		fatalf("write %s: %v", change.path, err)
	}
}

func updateMetainfoRelease(path, version, date, summary string) {
	input, err := os.ReadFile(path)
	if err != nil {
		fatalf("read %s: %v", path, err)
	}
	output, err := upsertMetainfoRelease(string(input), version, date, summary)
	if err != nil {
		fatalf("update %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(output), 0o644); err != nil {
		fatalf("write %s: %v", path, err)
	}
}

func upsertMetainfoRelease(input, version, date, summary string) (string, error) {
	releasePattern := regexp.MustCompile(`(<release version="` + regexp.QuoteMeta(version) + `" date=")[^"]+("\s*>)`)
	if releasePattern.MatchString(input) {
		return releasePattern.ReplaceAllString(input, "${1}"+date+"${2}"), nil
	}

	marker := "<releases>"
	if !strings.Contains(input, marker) {
		return "", fmt.Errorf("releases element not found")
	}
	if strings.TrimSpace(summary) == "" {
		summary = fmt.Sprintf("Clustta %s release.", version)
	}
	var escapedSummary bytes.Buffer
	if err := xml.EscapeText(&escapedSummary, []byte(summary)); err != nil {
		return "", fmt.Errorf("escape AppStream summary: %w", err)
	}
	entry := fmt.Sprintf(`
    <release version="%s" date="%s">
      <description>
        <p>%s</p>
      </description>
    </release>`, version, date, escapedSummary.String())
	return strings.Replace(input, marker, marker+entry, 1), nil
}

func updateConfigVersion(version string) {
	path := "build/config.yml"
	input, err := os.ReadFile(path)
	if err != nil {
		fatalf("read %s: %v", path, err)
	}

	lines := strings.SplitAfter(string(input), "\n")
	updated := false
	inInfo := false
	for i, line := range lines {
		body, lineEnding := splitLineEnding(line)
		trimmed := strings.TrimSpace(body)

		if trimmed == "info:" {
			inInfo = true
			continue
		}
		if inInfo && body != "" && !strings.HasPrefix(body, " ") && !strings.HasPrefix(body, "\t") {
			inInfo = false
		}
		if inInfo && strings.HasPrefix(strings.TrimLeft(body, " \t"), "version:") {
			indent := body[:len(body)-len(strings.TrimLeft(body, " \t"))]
			lines[i] = indent + `version: "` + version + `"` + lineEnding
			updated = true
			break
		}
	}
	if !updated {
		fatalf("no info.version line found in %s", path)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "")), 0o644); err != nil {
		fatalf("write %s: %v", path, err)
	}
}

func splitLineEnding(line string) (string, string) {
	lineEnding := ""
	if strings.HasSuffix(line, "\n") {
		lineEnding = "\n"
		line = strings.TrimSuffix(line, "\n")
	}
	if strings.HasSuffix(line, "\r") {
		lineEnding = "\r" + lineEnding
		line = strings.TrimSuffix(line, "\r")
	}
	return line, lineEnding
}

func macOSBundleVersion(build, packageVersion string) (string, error) {
	value := strings.TrimSpace(build)
	if value == "" {
		value = packageVersion
	}
	if !regexp.MustCompile(`^[0-9]+(?:\.[0-9]+){0,2}$`).MatchString(value) {
		return "", fmt.Errorf("macOS build must contain one to three numeric components, got %q", value)
	}
	return value, nil
}

func msixPackageVersion(version string) string {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return version
	}
	return parts[0] + "." + parts[1] + "." + parts[2] + ".0"
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "release-version: "+format+"\n", args...)
	os.Exit(1)
}
