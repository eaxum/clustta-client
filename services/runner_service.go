package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	runnersDirectoryEnvironment           = "CLUSTTA_RUNNERS_DIR"
	runnerScreenshotsDirectoryEnvironment = "CLUSTTA_RUNNER_SCREENSHOTS_DIR"
	runnersRepositoryName                 = "clustta-runners"
	docsRepositoryName                    = "clustta-docs"
	runnersSubdirectory                   = "runners"
	screenshotDirectoryPermission         = 0o755
	screenshotFilePermission              = 0o644
)

var runnerIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

type RunnerService struct{}

type RunnerSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Mode        string `json:"mode,omitempty"`
}

func (s *RunnerService) ListRunners() ([]RunnerSummary, error) {
	directory, err := resolveRunnersDirectory()
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, fmt.Errorf("read runners directory: %w", err)
	}

	runners := make([]RunnerSummary, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			continue
		}

		contents, err := os.ReadFile(filepath.Join(directory, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read runner %q: %w", entry.Name(), err)
		}

		var runner RunnerSummary
		if err := json.Unmarshal(contents, &runner); err != nil {
			return nil, fmt.Errorf("parse runner %q: %w", entry.Name(), err)
		}
		if err := validateRunnerSummary(runner, entry.Name()); err != nil {
			return nil, err
		}
		runners = append(runners, runner)
	}

	sort.Slice(runners, func(i, j int) bool {
		return strings.ToLower(runners[i].Name) < strings.ToLower(runners[j].Name)
	})
	return runners, nil
}

func (s *RunnerService) LoadRunner(id string) (string, error) {
	if !runnerIDPattern.MatchString(id) {
		return "", errors.New("invalid runner ID")
	}

	directory, err := resolveRunnersDirectory()
	if err != nil {
		return "", err
	}

	contents, err := os.ReadFile(filepath.Join(directory, id+".json"))
	if err != nil {
		return "", fmt.Errorf("read runner %q: %w", id, err)
	}
	return string(contents), nil
}

// CaptureScreenshot saves a PNG of the main Clustta window under the docs screenshots directory.
func (s *RunnerService) CaptureScreenshot(name string) (string, error) {
	if !runnerIDPattern.MatchString(name) {
		return "", errors.New("invalid screenshot name")
	}

	directory, err := resolveScreenshotsDirectory()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(directory, screenshotDirectoryPermission); err != nil {
		return "", fmt.Errorf("create screenshot directory: %w", err)
	}

	encoded, err := captureMainWindowPNG()
	if err != nil {
		return "", err
	}

	outputPath := filepath.Join(directory, name+".png")
	if err := os.WriteFile(outputPath, encoded, screenshotFilePermission); err != nil {
		return "", fmt.Errorf("write screenshot %q: %w", name, err)
	}
	return outputPath, nil
}

func resolveScreenshotsDirectory() (string, error) {
	if configured := strings.TrimSpace(os.Getenv(runnerScreenshotsDirectoryEnvironment)); configured != "" {
		return filepath.Abs(configured)
	}

	workingDirectory, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	return filepath.Abs(filepath.Join(workingDirectory, "..", docsRepositoryName, "docs", "public", "images", "docs"))
}

func resolveRunnersDirectory() (string, error) {
	if configured := strings.TrimSpace(os.Getenv(runnersDirectoryEnvironment)); configured != "" {
		return filepath.Abs(configured)
	}

	workingDirectory, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	return filepath.Abs(filepath.Join(workingDirectory, "..", runnersRepositoryName, runnersSubdirectory))
}

func validateRunnerSummary(runner RunnerSummary, filename string) error {
	if !runnerIDPattern.MatchString(runner.ID) {
		return fmt.Errorf("runner %q has an invalid ID", filename)
	}
	if runner.ID+".json" != filename {
		return fmt.Errorf("runner %q ID does not match its filename", filename)
	}
	if strings.TrimSpace(runner.Name) == "" {
		return fmt.Errorf("runner %q has no name", filename)
	}
	return nil
}
