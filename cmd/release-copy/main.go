package main

import (
	"flag"
	"fmt"
	"os"

	releasecopy "clustta/internal/release"
)

const (
	formatFull   = "full"
	formatGitHub = "github"
	formatJSON   = "json"
	formatApple  = "apple"
)

func main() {
	manifestPath := flag.String("manifest", "", "path to the release manifest")
	outputPath := flag.String("output", "", "path to write generated copy")
	format := flag.String("format", formatFull, "output format: full, github, json, or apple")
	check := flag.Bool("check", false, "verify output is current without writing it")
	flag.Parse()

	if *manifestPath == "" || *outputPath == "" {
		fatalf("manifest and output are required")
	}
	manifest, err := releasecopy.Load(*manifestPath)
	if err != nil {
		fatalf("%v", err)
	}

	content := ""
	switch *format {
	case formatFull:
		content = manifest.RenderReleaseCopy()
	case formatGitHub:
		content = manifest.RenderGitHubNotes()
	case formatJSON:
		content, err = manifest.RenderAnnouncementJSON()
		if err != nil {
			fatalf("%v", err)
		}
	case formatApple:
		content = manifest.Apple.Body
	default:
		fatalf("unsupported format %q", *format)
	}

	if *check {
		existing, err := os.ReadFile(*outputPath)
		if err != nil {
			fatalf("read output: %v", err)
		}
		if string(existing) != content {
			fatalf("%s is out of date; regenerate it from %s", *outputPath, *manifestPath)
		}
		fmt.Printf("Validated %s\n", *outputPath)
		return
	}

	if err := os.WriteFile(*outputPath, []byte(content), 0o644); err != nil {
		fatalf("write output: %v", err)
	}
	fmt.Printf("Generated %s\n", *outputPath)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "release-copy: "+format+"\n", args...)
	os.Exit(1)
}
