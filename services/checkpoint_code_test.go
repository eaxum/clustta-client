package services

import (
	"os"
	"path/filepath"
	"testing"

	"clustta/internal/utils"
)

func TestReadCodeCheckpointDoesNotReplaceWorkingFile(t *testing.T) {
	projectPath, projectRoot := prepareCodeFileProject(t)
	db, err := utils.OpenDb(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("UPDATE role SET view_checkpoint = 1 WHERE id = 'admin-role'"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}

	filePath := filepath.Join(projectRoot, "script.py")
	checkpointContent := "print('checkpoint')\n"
	if err = os.WriteFile(filePath, []byte(checkpointContent), 0o644); err != nil {
		t.Fatal(err)
	}
	tracked, err := trackAsset(projectPath, TrackAssetOptions{FilePath: filePath}, nil)
	if err != nil {
		t.Fatal(err)
	}

	workingContent := "print('working')\n"
	if err = os.WriteFile(filePath, []byte(workingContent), 0o644); err != nil {
		t.Fatal(err)
	}
	document, err := (&CheckpointService{}).ReadCodeCheckpoint(
		projectPath,
		tracked.Asset.Id,
		tracked.Checkpoint.Id,
	)
	if err != nil {
		t.Fatal(err)
	}
	if document.Content != checkpointContent {
		t.Fatalf("expected checkpoint content %q, got %q", checkpointContent, document.Content)
	}
	workingData, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(workingData) != workingContent {
		t.Fatalf("expected working file to remain %q, got %q", workingContent, workingData)
	}
}
