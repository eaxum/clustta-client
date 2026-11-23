package services

import (
	"clustta/internal/settings"
	"clustta/internal/utils"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func prepareCodeFileProject(t *testing.T) (string, string) {
	t.Helper()
	projectPath, projectRoot := setupTrackAssetProject(t)
	db, err := utils.OpenDb(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE role SET update_asset = 1 WHERE id = 'admin-role'"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	settings.SetActiveProjectWorkingDir(projectRoot)
	return projectPath, projectRoot
}

func TestFindCodeFileTypeMatchesExactFilename(t *testing.T) {
	fileType, recognized := findCodeFileType("Dockerfile")
	if !recognized || fileType.ID != "container" {
		t.Fatalf("expected Dockerfile to match container type, got %#v", fileType)
	}
}

func TestFindCodeFileTypeMatchesCaseInsensitiveExtension(t *testing.T) {
	fileType, recognized := findCodeFileType("Component.TSX")
	if !recognized || fileType.LanguageID != "typescript" {
		t.Fatalf("expected TSX to match TypeScript, got %#v", fileType)
	}
}

func TestFindCodeFileTypePrefersCompoundExtension(t *testing.T) {
	fileType, recognized := findCodeFileType("types.d.ts")
	if !recognized || fileType.ID != "typescript" {
		t.Fatalf("expected .d.ts to match TypeScript, got %#v", fileType)
	}
}

func TestDecodeCodeFileRejectsBinaryContent(t *testing.T) {
	_, _, valid := decodeCodeFile([]byte{'a', 0, 'b'})
	if valid {
		t.Fatal("expected content containing a null byte to be rejected")
	}
}

func TestDecodeCodeFilePreservesUTF8BOM(t *testing.T) {
	content, encoding, valid := decodeCodeFile([]byte{0xef, 0xbb, 0xbf, 'h', 'i'})
	if !valid || encoding != "utf-8-bom" || content != "hi" {
		t.Fatalf("unexpected decoded result: %q %q %t", content, encoding, valid)
	}
}

func TestCodeFileEncodingRoundTripsUTF16(t *testing.T) {
	encoded := encodeCodeFile("hello", "utf-16-le")
	content, encoding, valid := decodeCodeFile(encoded)
	if !valid || encoding != "utf-16-le" || content != "hello" {
		t.Fatalf("unexpected decoded result: %q %q %t", content, encoding, valid)
	}
}

func TestWriteCodeFileSkipsUnchangedContent(t *testing.T) {
	projectPath, projectRoot := prepareCodeFileProject(t)
	path := filepath.Join(projectRoot, "script.py")
	if err := os.WriteFile(path, []byte("print('hello')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !settings.IsPathAllowed(path) {
		t.Fatalf("expected test path to be allowed: %s", path)
	}
	originalTime := time.Unix(1_700_000_000, 0)
	if err := os.Chtimes(path, originalTime, originalTime); err != nil {
		t.Fatal(err)
	}
	service := &FSService{}
	document, err := service.ReadCodeFile(projectPath, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.WriteCodeFile(projectPath, path, document.Content, document.ContentIdentity); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(originalTime) {
		t.Fatalf("expected unchanged file timestamp, got %s", info.ModTime())
	}
}

func TestCreateCodeFileCreatesScriptInProjectDirectory(t *testing.T) {
	projectPath, projectRoot := prepareCodeFileProject(t)
	directory := filepath.Join(projectRoot, "Scripts")
	if err := os.Mkdir(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	document, err := (&FSService{}).CreateCodeFile(projectPath, "Scripts", "validate.py", "print('ok')\n")
	if err != nil {
		t.Fatal(err)
	}
	if document.Path != filepath.Join(directory, "validate.py") {
		t.Fatalf("unexpected script path: %s", document.Path)
	}
	if document.Content != "print('ok')\n" {
		t.Fatalf("unexpected script content: %q", document.Content)
	}
}

func TestCreateCodeFileRejectsExistingFile(t *testing.T) {
	projectPath, projectRoot := prepareCodeFileProject(t)
	path := filepath.Join(projectRoot, "validate.py")
	if err := os.WriteFile(path, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (&FSService{}).CreateCodeFile(projectPath, "", "validate.py", "replacement"); err == nil {
		t.Fatal("expected existing script creation to fail")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "original" {
		t.Fatalf("existing script was overwritten: %q", data)
	}
}

func TestCreateCodeFileRejectsOutsideDirectory(t *testing.T) {
	projectPath, _ := prepareCodeFileProject(t)
	outsideRoot := t.TempDir()
	if _, err := (&FSService{}).CreateCodeFile(projectPath, outsideRoot, "validate.py", "print('no')"); err == nil {
		t.Fatal("expected outside script directory to be rejected")
	}
}

func TestSearchCodeFilesIncludesUnknownTextFiles(t *testing.T) {
	projectPath, projectRoot := prepareCodeFileProject(t)
	path := filepath.Join(projectRoot, "custom.notes")
	if err := os.WriteFile(path, []byte("searchable text"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !settings.IsPathAllowed(path) {
		t.Fatalf("expected test path to be allowed: %s", path)
	}
	results, err := (&FSService{}).SearchCodeFiles(projectPath, "searchable", 10, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Path != path || results[0].LanguageID != "plaintext" {
		t.Fatalf("unexpected search results: %#v", results)
	}
}

func TestSearchCodeFilesAppliesIgnoreRules(t *testing.T) {
	projectPath, projectRoot := prepareCodeFileProject(t)
	ignoredDirectory := filepath.Join(projectRoot, "generated")
	if err := os.MkdirAll(ignoredDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ignoredDirectory, "ignored.py"), []byte("needle"), 0o644); err != nil {
		t.Fatal(err)
	}
	results, err := (&FSService{}).SearchCodeFiles(projectPath, "needle", 10, []string{"generated/"})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 0 {
		t.Fatalf("expected ignored file to be excluded, got %#v", results)
	}
}

func TestClassifyCodeFileReportsMissingPath(t *testing.T) {
	projectPath, projectRoot := prepareCodeFileProject(t)
	classification, err := (&FSService{}).ClassifyCodeFile(projectPath, filepath.Join(projectRoot, "missing.py"))
	if err == nil || classification.Reason != "missing" {
		t.Fatalf("expected missing reason, got %#v, %v", classification, err)
	}
}

func TestReadCodeFileRejectsPathOutsideRequestedProject(t *testing.T) {
	projectPath, _ := prepareCodeFileProject(t)
	outsideRoot, err := os.MkdirTemp(".", ".code-file-outside-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(outsideRoot) })
	path := filepath.Join(outsideRoot, "script.py")
	if err := os.WriteFile(path, []byte("print('outside')"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (&FSService{}).ReadCodeFile(projectPath, path); err == nil {
		t.Fatal("expected path outside requested project to be rejected")
	}
}
