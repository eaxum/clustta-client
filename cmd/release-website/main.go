package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	releasecopy "clustta/internal/release"
)

type websiteRelease struct {
	Version      string                       `json:"version"`
	ChangelogURL string                       `json:"changelogUrl"`
	Features     []releasecopy.WebsiteFeature `json:"features"`
}

func main() {
	manifestPath := flag.String("manifest", "", "release manifest path")
	outputPath := flag.String("output", "", "website JSON output path")
	flag.Parse()

	if *manifestPath == "" || *outputPath == "" {
		fatalf("manifest and output are required")
	}
	manifest, err := releasecopy.Load(*manifestPath)
	if err != nil {
		fatalf("%v", err)
	}
	content, err := json.MarshalIndent(websiteRelease{
		Version:      manifest.Version,
		ChangelogURL: manifest.Website.ChangelogURL,
		Features:     manifest.Website.Features,
	}, "", "  ")
	if err != nil {
		fatalf("encode website release: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(*outputPath), 0o755); err != nil {
		fatalf("create output directory: %v", err)
	}
	if err := os.WriteFile(*outputPath, append(content, '\n'), 0o644); err != nil {
		fatalf("write website release: %v", err)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "release-website: "+format+"\n", args...)
	os.Exit(1)
}
