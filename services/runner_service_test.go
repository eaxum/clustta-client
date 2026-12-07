//go:build !production

package services

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunnerServiceListsAndLoadsRunners(t *testing.T) {
	directory := t.TempDir()
	t.Setenv(runnersDirectoryEnvironment, directory)
	require.NoError(t, os.WriteFile(
		filepath.Join(directory, "new-project.json"),
		[]byte(`{"id":"new-project","name":"New project","description":"Creates a project"}`),
		0o600,
	))

	service := &RunnerService{}
	runners, err := service.ListRunners()
	require.NoError(t, err)
	require.Equal(t, []RunnerSummary{{
		ID:          "new-project",
		Name:        "New project",
		Description: "Creates a project",
	}}, runners)

	contents, err := service.LoadRunner("new-project")
	require.NoError(t, err)
	require.Contains(t, contents, `"id":"new-project"`)
}

func TestRunnerServiceRejectsInvalidID(t *testing.T) {
	service := &RunnerService{}
	_, err := service.LoadRunner("../outside")
	require.EqualError(t, err, "invalid runner ID")
}

func TestRunnerServiceCaptureScreenshotValidatesNameAndResolvesDir(t *testing.T) {
	service := &RunnerService{}
	_, err := service.CaptureScreenshot("../escape")
	require.EqualError(t, err, "invalid screenshot name")

	customDir := filepath.Join(t.TempDir(), "docs-media")
	t.Setenv(runnerScreenshotsDirectoryEnvironment, customDir)
	resolved, err := resolveScreenshotsDirectory()
	require.NoError(t, err)
	expected, err := filepath.Abs(customDir)
	require.NoError(t, err)
	require.Equal(t, expected, resolved)
}
