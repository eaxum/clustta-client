package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	releasecopy "clustta/internal/release"
)

const (
	defaultBranch       = "main"
	releaseWorkflowFile = "release.yml"
	releaseCopyPath     = "docs/changelogs/release-copy.md"
)

func main() {
	version := flag.String("version", "", "release version without the v prefix")
	channel := flag.String("channel", releasecopy.ChannelStable, "release channel: stable or beta")
	flag.Parse()

	if strings.TrimSpace(*version) == "" {
		fatalf("version is required")
	}
	manifestPath := filepath.ToSlash(filepath.Join("docs", "changelogs", "releases", *version+".yml"))
	manifest, err := releasecopy.Load(manifestPath)
	if err != nil {
		fatalf("%v", err)
	}
	if manifest.Version != *version {
		fatalf("manifest version %s does not match requested version %s", manifest.Version, *version)
	}
	if manifest.Channel != *channel {
		fatalf("manifest channel %s does not match requested channel %s", manifest.Channel, *channel)
	}

	requireCleanWorkingTree()
	stampRelease(manifest)
	writeReleaseCopy(manifest)
	if status := gitOutput("status", "--porcelain"); status != "" {
		fmt.Println("Release metadata was prepared and validated.")
		fmt.Println("Review and commit the changes, merge them to the release branch, then run the same command again.")
		fmt.Println(status)
		return
	}

	branch := gitOutput("branch", "--show-current")
	if branch == "" {
		fatalf("release must run from a branch, not a detached HEAD")
	}
	if manifest.Channel == releasecopy.ChannelStable && branch != defaultBranch {
		fatalf("stable releases must be dispatched from %s, current branch is %s", defaultBranch, branch)
	}
	requirePushedCommit(branch)

	commit := gitOutput("rev-parse", "HEAD")
	confirmation := fmt.Sprintf("release %s %s", manifest.Tag, manifest.Channel)
	fmt.Printf("\nRelease: %s\nChannel: %s\nCommit: %s\nHeadline: %s\n\n", manifest.Tag, manifest.Channel, commit, manifest.Headline)
	fmt.Printf("Type %q to dispatch the draft release workflow: ", confirmation)
	answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		fatalf("read confirmation: %v", err)
	}
	if strings.TrimSpace(answer) != confirmation {
		fatalf("confirmation did not match; release was not dispatched")
	}

	runCommand("gh", "workflow", "run", releaseWorkflowFile,
		"--ref", defaultBranch,
		"-f", "version="+manifest.Version,
		"-f", "channel="+manifest.Channel,
		"-f", "commit="+commit,
	)
	fmt.Printf("Dispatched %s for %s at %s\n", releaseWorkflowFile, manifest.Tag, commit)
}

func requireCleanWorkingTree() {
	if status := gitOutput("status", "--porcelain"); status != "" {
		fatalf("working tree must be clean before preparing a release:\n%s", status)
	}
}

func stampRelease(manifest releasecopy.Manifest) {
	runCommand("go", "run", "./cmd/release-version",
		"-version", manifest.Version,
		"-date", manifest.ReleaseDate,
		"-summary", manifest.ShortSummary,
	)
}

func writeReleaseCopy(manifest releasecopy.Manifest) {
	content := []byte(manifest.RenderReleaseCopy())
	existing, err := os.ReadFile(releaseCopyPath)
	if err == nil && bytes.Equal(existing, content) {
		return
	}
	if err != nil && !os.IsNotExist(err) {
		fatalf("read %s: %v", releaseCopyPath, err)
	}
	if err := os.WriteFile(releaseCopyPath, content, 0o644); err != nil {
		fatalf("write %s: %v", releaseCopyPath, err)
	}
}

func requirePushedCommit(branch string) {
	upstream, err := commandOutput("git", "rev-parse", "--abbrev-ref", "@{upstream}")
	if err != nil {
		fatalf("branch %s must have an upstream before release dispatch", branch)
	}
	localCommit := gitOutput("rev-parse", "HEAD")
	upstreamCommit := gitOutput("rev-parse", strings.TrimSpace(upstream))
	if localCommit != upstreamCommit {
		fatalf("local commit %s does not match pushed upstream commit %s", localCommit, upstreamCommit)
	}
}

func gitOutput(args ...string) string {
	output, err := commandOutput("git", args...)
	if err != nil {
		fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(output)
}

func commandOutput(name string, args ...string) (string, error) {
	command := exec.Command(name, args...)
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return string(output), nil
}

func runCommand(name string, args ...string) {
	command := exec.Command(name, args...)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	command.Stdin = os.Stdin
	if err := command.Run(); err != nil {
		fatalf("%s failed: %v", name, err)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "release: "+format+"\n", args...)
	os.Exit(1)
}
