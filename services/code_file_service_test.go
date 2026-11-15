package services

import (
	"clustta/internal/settings"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func prepareCodeFileProject(t *testing.T) string {
	t.Helper()
	projectRoot, err := os.MkdirTemp(".", ".code-file-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(projectRoot) })
	settings.SetActiveProjectWorkingDir(projectRoot)
	return projectRoot
}

func TestFindCodeFileTypeMatchesExactFilename(t *testing.T) {
	fileType, recognized := findCodeFileType("Dockerfile")
	if !recognized || fileType.ID != "build" {
		t.Fatalf("expected Dockerfile to match build type, got %#v", fileType)
	}
}

func TestFindCodeFileTypeMatchesCaseInsensitiveExtension(t *testing.T) {
	fileType, recognized := findCodeFileType("Component.TSX")
	if !recognized || fileType.LanguageID != "typescript" {
		t.Fatalf("expected TSX to match TypeScript, got %#v", fileType)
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
	projectRoot := prepareCodeFileProject(t)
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
	document, err := service.ReadCodeFile(projectRoot, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.WriteCodeFile(projectRoot, path, document.Content, document.ContentIdentity); err != nil {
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

func TestSearchCodeFilesIncludesUnknownTextFiles(t *testing.T) {
	projectRoot := prepareCodeFileProject(t)
	path := filepath.Join(projectRoot, "custom.notes")
	if err := os.WriteFile(path, []byte("searchable text"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !settings.IsPathAllowed(path) {
		t.Fatalf("expected test path to be allowed: %s", path)
	}
	results, err := (&FSService{}).SearchCodeFiles(projectRoot, "searchable", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Path != path || results[0].LanguageID != "plaintext" {
		t.Fatalf("unexpected search results: %#v", results)
	}
}

func TestReadCodeFileRejectsPathOutsideRequestedProject(t *testing.T) {
	projectRoot := prepareCodeFileProject(t)
	outsideRoot, err := os.MkdirTemp(".", ".code-file-outside-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(outsideRoot) })
	path := filepath.Join(outsideRoot, "script.py")
	if err := os.WriteFile(path, []byte("print('outside')"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (&FSService{}).ReadCodeFile(projectRoot, path); err == nil {
		t.Fatal("expected path outside requested project to be rejected")
	}
}
