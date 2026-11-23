package services

import (
	"bytes"
	"clustta/internal/error_service"
	"clustta/internal/ignore"
	"clustta/internal/repository"
	"clustta/internal/repository/models"
	"clustta/internal/utils"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"
)

const (
	codeFileMaximumBytes = 5 * 1024 * 1024
	codeSearchLimit      = 200
)

type CodeFileType struct {
	ID         string   `json:"id"`
	LanguageID string   `json:"language_id"`
	Extensions []string `json:"extensions"`
	Filenames  []string `json:"filenames"`
	CanOpen    bool     `json:"can_open"`
	CanEdit    bool     `json:"can_edit"`
	CanDiff    bool     `json:"can_diff"`
	CanSearch  bool     `json:"can_search"`
}

type CodeFileClassification struct {
	Recognized bool   `json:"recognized"`
	Text       bool   `json:"text"`
	LanguageID string `json:"language_id"`
	Encoding   string `json:"encoding"`
	LineEnding string `json:"line_ending"`
	Editable   bool   `json:"editable"`
	Diffable   bool   `json:"diffable"`
	Searchable bool   `json:"searchable"`
	ReadOnly   bool   `json:"read_only"`
	Reason     string `json:"reason"`
	Size       int64  `json:"size"`
}

type CodeFileDocument struct {
	Path            string                 `json:"path"`
	Name            string                 `json:"name"`
	Content         string                 `json:"content"`
	ContentIdentity string                 `json:"content_identity"`
	Classification  CodeFileClassification `json:"classification"`
}

type CodeFileSearchResult struct {
	Path       string `json:"path"`
	Name       string `json:"name"`
	LanguageID string `json:"language_id"`
	Line       int    `json:"line,omitempty"`
	Preview    string `json:"preview,omitempty"`
}

var codeFileTypes = []CodeFileType{
	{ID: "plaintext", LanguageID: "plaintext", Extensions: []string{".txt", ".log", ".rst"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "markdown", LanguageID: "markdown", Extensions: []string{".md"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "json", LanguageID: "json", Extensions: []string{".json", ".jsonc"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "yaml", LanguageID: "yaml", Extensions: []string{".yaml", ".yml"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "configuration", LanguageID: "ini", Extensions: []string{".toml", ".ini", ".cfg", ".conf", ".env", ".editorconfig"}, Filenames: []string{".env", ".editorconfig", ".gitignore", ".gitattributes"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "xml", LanguageID: "xml", Extensions: []string{".xml"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "csv", LanguageID: "plaintext", Extensions: []string{".csv"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "web", LanguageID: "html", Extensions: []string{".html", ".htm", ".vue"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "styles", LanguageID: "css", Extensions: []string{".css", ".scss", ".less"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "javascript", LanguageID: "javascript", Extensions: []string{".js", ".jsx", ".mjs", ".cjs"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "typescript", LanguageID: "typescript", Extensions: []string{".d.ts", ".ts", ".tsx"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "python", LanguageID: "python", Extensions: []string{".py"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "go", LanguageID: "go", Extensions: []string{".go"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "rust", LanguageID: "rust", Extensions: []string{".rs"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "cpp", LanguageID: "cpp", Extensions: []string{".c", ".h", ".cpp", ".hpp", ".cc"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "csharp", LanguageID: "csharp", Extensions: []string{".cs"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "java", LanguageID: "java", Extensions: []string{".java"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "lua", LanguageID: "lua", Extensions: []string{".lua"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "shader", LanguageID: "plaintext", Extensions: []string{".gd", ".shader", ".glsl", ".vert", ".frag", ".hlsl", ".cginc", ".usf", ".ush"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "shell", LanguageID: "shell", Extensions: []string{".sh"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "powershell", LanguageID: "powershell", Extensions: []string{".ps1"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "batch", LanguageID: "bat", Extensions: []string{".bat", ".cmd"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "build", LanguageID: "plaintext", Extensions: []string{".cmake"}, Filenames: []string{"Makefile", "CMakeLists.txt"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
	{ID: "container", LanguageID: "dockerfile", Filenames: []string{"Dockerfile", "Containerfile"}, CanOpen: true, CanEdit: true, CanDiff: true, CanSearch: true},
}

func (f *FSService) ListCodeFileTypes() []CodeFileType {
	return append([]CodeFileType(nil), codeFileTypes...)
}

func (f *FSService) ClassifyCodeFile(projectPath, path string) (CodeFileClassification, error) {
	projectRoot, err := codeProjectRoot(projectPath)
	if err != nil {
		return CodeFileClassification{}, err
	}
	canonicalPath, err := canonicalCodeFilePath(projectRoot, path)
	if err != nil {
		return CodeFileClassification{Reason: "outside_project"}, err
	}
	if err := authorizeCodeFile(projectPath, projectRoot, canonicalPath, false); err != nil {
		return CodeFileClassification{
			ReadOnly: true,
			Reason:   "permission_denied",
		}, nil
	}
	return classifyCodeFile(canonicalPath)
}

func classifyCodeFile(canonicalPath string) (CodeFileClassification, error) {
	info, err := os.Stat(canonicalPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return CodeFileClassification{Reason: "missing"}, err
		}
		return CodeFileClassification{}, err
	}
	if info.IsDir() {
		return CodeFileClassification{Reason: "unsupported_type"}, nil
	}

	classification := CodeFileClassification{Size: info.Size()}
	fileType, recognized := findCodeFileType(filepath.Base(canonicalPath))
	classification.Recognized = recognized
	if recognized {
		classification.LanguageID = fileType.LanguageID
	}
	if info.Size() > codeFileMaximumBytes {
		classification.Reason = "file_too_large"
		return classification, nil
	}

	data, err := os.ReadFile(canonicalPath)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			classification.Reason = "permission_denied"
			return classification, nil
		}
		return classification, err
	}
	content, encoding, ok := decodeCodeFile(data)
	if !ok {
		classification.Reason = "unsupported_encoding"
		if bytes.IndexByte(data, 0) >= 0 {
			classification.Reason = "binary_content"
		}
		return classification, nil
	}

	classification.Text = true
	classification.Encoding = encoding
	classification.LineEnding = detectLineEnding(content)
	classification.Editable = fileType.CanEdit || !recognized
	classification.Diffable = fileType.CanDiff || !recognized
	classification.Searchable = fileType.CanSearch || !recognized
	classification.ReadOnly = info.Mode().Perm()&0200 == 0
	if classification.ReadOnly {
		classification.Editable = false
		classification.Reason = "permission_denied"
	}
	if !recognized {
		classification.LanguageID = "plaintext"
	}
	return classification, nil
}

func (f *FSService) ReadCodeFile(projectPath, path string) (CodeFileDocument, error) {
	projectRoot, err := codeProjectRoot(projectPath)
	if err != nil {
		return CodeFileDocument{}, err
	}
	if err := authorizeCodeFile(projectPath, projectRoot, path, false); err != nil {
		return CodeFileDocument{}, fmt.Errorf("authorize code file read: %w", err)
	}
	canonicalPath, err := canonicalCodeFilePath(projectRoot, path)
	if err != nil {
		return CodeFileDocument{}, err
	}
	classification, err := classifyCodeFile(canonicalPath)
	if err != nil {
		return CodeFileDocument{}, err
	}
	if !classification.Text {
		return CodeFileDocument{}, fmt.Errorf("file is not editable text: %s", classification.Reason)
	}

	data, err := os.ReadFile(canonicalPath)
	if err != nil {
		return CodeFileDocument{}, err
	}
	content, _, _ := decodeCodeFile(data)
	return CodeFileDocument{
		Path:            canonicalPath,
		Name:            filepath.Base(canonicalPath),
		Content:         content,
		ContentIdentity: codeContentIdentity(data),
		Classification:  classification,
	}, nil
}

func (f *FSService) WriteCodeFile(projectPath, path, content, expectedIdentity string) (CodeFileDocument, error) {
	projectRoot, err := codeProjectRoot(projectPath)
	if err != nil {
		return CodeFileDocument{}, err
	}
	if err := authorizeCodeFile(projectPath, projectRoot, path, true); err != nil {
		return CodeFileDocument{}, fmt.Errorf("authorize code file write: %w", err)
	}
	document, err := f.ReadCodeFile(projectPath, path)
	if err != nil {
		return CodeFileDocument{}, err
	}
	if !document.Classification.Editable {
		return CodeFileDocument{}, fmt.Errorf("file is not editable: %s", document.Classification.Reason)
	}
	if document.ContentIdentity != expectedIdentity {
		return CodeFileDocument{}, errors.New("file changed since it was opened")
	}

	encoded := encodeCodeFile(content, document.Classification.Encoding)
	if codeContentIdentity(encoded) == document.ContentIdentity {
		return document, nil
	}
	temporary, err := os.CreateTemp(filepath.Dir(document.Path), ".clustta-code-*.tmp")
	if err != nil {
		return CodeFileDocument{}, err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if _, err := temporary.Write(encoded); err != nil {
		temporary.Close()
		return CodeFileDocument{}, err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return CodeFileDocument{}, err
	}
	if err := temporary.Close(); err != nil {
		return CodeFileDocument{}, err
	}
	info, err := os.Stat(document.Path)
	if err != nil {
		return CodeFileDocument{}, err
	}
	if err := os.Chmod(temporaryPath, info.Mode()); err != nil {
		return CodeFileDocument{}, err
	}
	if err := replaceCodeFile(temporaryPath, document.Path); err != nil {
		return CodeFileDocument{}, err
	}
	return f.ReadCodeFile(projectPath, document.Path)
}

func (f *FSService) CreateCodeFile(projectPath, directory, name, content string) (CodeFileDocument, error) {
	if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\\`) {
		return CodeFileDocument{}, errors.New("script name must be a filename")
	}
	if len([]byte(content)) > codeFileMaximumBytes {
		return CodeFileDocument{}, errors.New("script content exceeds the editor size limit")
	}
	fileType, recognized := findCodeFileType(name)
	if !recognized || !fileType.CanEdit {
		return CodeFileDocument{}, errors.New("script type is not supported by the Code Editor")
	}

	projectRoot, err := codeProjectRoot(projectPath)
	if err != nil {
		return CodeFileDocument{}, err
	}
	destinationDirectory := filepath.Clean(directory)
	if directory == "" || directory == "." {
		destinationDirectory = projectRoot
	} else if !filepath.IsAbs(destinationDirectory) || filepath.VolumeName(destinationDirectory) == "" {
		destinationDirectory = filepath.Join(projectRoot, strings.TrimLeft(directory, `/\\`))
	}
	targetPath := filepath.Join(destinationDirectory, name)
	canonicalPath, err := canonicalCodeFilePath(projectRoot, targetPath)
	if err != nil {
		return CodeFileDocument{}, fmt.Errorf("resolve script path: %w", err)
	}
	if err := authorizeCodeFile(projectPath, projectRoot, canonicalPath, true); err != nil {
		return CodeFileDocument{}, fmt.Errorf("authorize code file creation: %w", err)
	}

	file, err := os.OpenFile(canonicalPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return CodeFileDocument{}, errors.New("a file with that name already exists")
		}
		return CodeFileDocument{}, fmt.Errorf("create code file: %w", err)
	}
	if _, err = file.Write([]byte(content)); err != nil {
		file.Close()
		_ = os.Remove(canonicalPath)
		return CodeFileDocument{}, fmt.Errorf("write code file: %w", err)
	}
	if err = file.Sync(); err != nil {
		file.Close()
		_ = os.Remove(canonicalPath)
		return CodeFileDocument{}, fmt.Errorf("sync code file: %w", err)
	}
	if err = file.Close(); err != nil {
		_ = os.Remove(canonicalPath)
		return CodeFileDocument{}, fmt.Errorf("close code file: %w", err)
	}
	document, err := f.ReadCodeFile(projectPath, canonicalPath)
	if err != nil {
		_ = os.Remove(canonicalPath)
		return CodeFileDocument{}, err
	}
	return document, nil
}

func codeProjectRoot(projectPath string) (string, error) {
	if projectPath == "" {
		return "", errors.New("project path is required")
	}
	db, err := utils.OpenDb(projectPath)
	if err != nil {
		return "", fmt.Errorf("open project database: %w", err)
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return "", fmt.Errorf("read project configuration: %w", err)
	}
	defer tx.Rollback()
	workingDirectory, err := utils.GetProjectWorkingDir(tx)
	if err != nil {
		return "", fmt.Errorf("get project working directory: %w", err)
	}
	if strings.TrimSpace(workingDirectory) == "" {
		return "", errors.New("project working directory is not configured")
	}
	return workingDirectory, nil
}

func authorizeCodeFile(projectPath, projectRoot, path string, write bool) error {
	canonicalPath, err := canonicalCodeFilePath(projectRoot, path)
	if err != nil {
		return err
	}
	relativePath, err := filepath.Rel(projectRoot, canonicalPath)
	if err != nil {
		return err
	}
	extension := filepath.Ext(relativePath)
	assetPath := strings.TrimSuffix(filepath.ToSlash(relativePath), extension)
	db, err := utils.OpenDb(projectPath)
	if err != nil {
		return fmt.Errorf("open project database: %w", err)
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return fmt.Errorf("begin code file authorization: %w", err)
	}
	defer tx.Rollback()
	asset, assetErr := repository.GetAssetByPath(tx, assetPath, extension)
	if assetErr != nil {
		if !errors.Is(assetErr, error_service.ErrAssetNotFound) {
			return fmt.Errorf("resolve code file asset: %w", assetErr)
		}
		if !write {
			return nil
		}
		_, role, roleErr := activeAssetRole(tx)
		if roleErr != nil {
			return roleErr
		}
		if !roleAllowsAssetAction(role, assetActionUpdate) {
			return errors.New("user does not have update_asset permission")
		}
		return nil
	}
	if write {
		return authorizeAssetActionTx(tx, assetActionUpdate, []string{asset.Id})
	}
	return authorizeCodeFileRead(tx, asset)
}

func authorizeCodeFileRead(tx *sqlx.Tx, asset models.Asset) error {
	user, role, err := activeAssetRole(tx)
	if err != nil {
		return err
	}
	if role.Name == "admin" || role.ViewAsset || asset.AssigneeId == user.Id {
		return nil
	}
	assets, err := repository.GetUserAssetsMinimal(tx, user.Id)
	if err != nil {
		return err
	}
	for _, visibleAsset := range assets {
		if visibleAsset.Id == asset.Id {
			return nil
		}
	}
	return errors.New("user does not have permission to view this asset")
}

func (f *FSService) SearchCodeFiles(projectPath, query string, maximumResults int, ignoreLines []string) ([]CodeFileSearchResult, error) {
	searchGeneration := f.codeSearchGeneration.Add(1)
	root, err := codeProjectRoot(projectPath)
	if err != nil {
		return nil, err
	}
	canonicalRoot, err := canonicalCodeFilePath(root, root)
	if err != nil {
		return nil, err
	}
	if maximumResults <= 0 || maximumResults > codeSearchLimit {
		maximumResults = codeSearchLimit
	}
	query = strings.ToLower(strings.TrimSpace(query))
	ignoreRules := ignore.CompileIgnoreLines(ignoreLines...)
	deniedPaths, err := deniedCodeSearchPaths(projectPath)
	if err != nil {
		return nil, err
	}
	results := make([]CodeFileSearchResult, 0)
	err = filepath.WalkDir(canonicalRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if searchGeneration != f.codeSearchGeneration.Load() {
			return filepath.SkipAll
		}
		if walkErr != nil || len(results) >= maximumResults {
			return walkErr
		}
		relativePath, relativeErr := filepath.Rel(canonicalRoot, path)
		if relativeErr != nil {
			return relativeErr
		}
		if relativePath != "." && ignoreRules.MatchesPath(filepath.ToSlash(relativePath)) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if path != canonicalRoot && strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if _, denied := deniedPaths[normalizeCodeFilePath(path)]; denied {
			return nil
		}
		info, infoErr := entry.Info()
		if infoErr != nil || info.Size() > codeFileMaximumBytes {
			return nil
		}
		fileType, recognized := findCodeFileType(entry.Name())
		languageID := "plaintext"
		if recognized {
			if !fileType.CanSearch {
				return nil
			}
			languageID = fileType.LanguageID
		}
		result := CodeFileSearchResult{Path: path, Name: entry.Name(), LanguageID: languageID}
		nameMatches := query == "" || strings.Contains(strings.ToLower(entry.Name()), query)
		if recognized && nameMatches {
			results = append(results, result)
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		content, _, valid := decodeCodeFile(data)
		if !valid {
			return nil
		}
		if !nameMatches {
			line, preview, found := findCodeSearchMatch(content, query)
			if !found {
				return nil
			}
			result.Line = line
			result.Preview = preview
		}
		results = append(results, result)
		return nil
	})
	return results, err
}

func deniedCodeSearchPaths(projectPath string) (map[string]struct{}, error) {
	denied := make(map[string]struct{})
	db, err := utils.OpenDb(projectPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tx, err := db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	user, role, err := activeAssetRole(tx)
	if err != nil {
		return nil, err
	}
	if role.Name == "admin" || role.ViewAsset {
		return denied, nil
	}
	visibleAssets, err := repository.GetUserAssetsMinimal(tx, user.Id)
	if err != nil {
		return nil, err
	}
	visibleIDs := make(map[string]struct{}, len(visibleAssets))
	for _, asset := range visibleAssets {
		visibleIDs[asset.Id] = struct{}{}
	}
	assets, err := repository.GetAssets(tx, false)
	if err != nil {
		return nil, err
	}
	for _, asset := range assets {
		if _, visible := visibleIDs[asset.Id]; visible || asset.AssigneeId == user.Id {
			continue
		}
		denied[normalizeCodeFilePath(asset.GetFilePath())] = struct{}{}
	}
	return denied, nil
}

func normalizeCodeFilePath(path string) string {
	return strings.ToLower(filepath.Clean(path))
}

func findCodeFileType(name string) (CodeFileType, bool) {
	for _, fileType := range codeFileTypes {
		for _, filename := range fileType.Filenames {
			if strings.EqualFold(name, filename) {
				return fileType, true
			}
		}
	}

	lowerName := strings.ToLower(name)
	types := append([]CodeFileType(nil), codeFileTypes...)
	sort.SliceStable(types, func(i, j int) bool {
		return longestExtension(types[i]) > longestExtension(types[j])
	})
	for _, fileType := range types {
		for _, extension := range fileType.Extensions {
			if strings.HasSuffix(lowerName, extension) {
				return fileType, true
			}
		}
	}
	return CodeFileType{}, false
}

func longestExtension(fileType CodeFileType) int {
	longest := 0
	for _, extension := range fileType.Extensions {
		if len(extension) > longest {
			longest = len(extension)
		}
	}
	return longest
}

func canonicalCodeFilePath(projectRoot, path string) (string, error) {
	absoluteRoot, err := filepath.Abs(projectRoot)
	if err != nil {
		return "", err
	}
	canonicalRoot, err := filepath.EvalSymlinks(absoluteRoot)
	if err != nil {
		return "", fmt.Errorf("resolve project root: %w", err)
	}
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	var canonicalPath string
	_, statErr := os.Lstat(absolutePath)
	if statErr == nil {
		canonicalPath, err = filepath.EvalSymlinks(absolutePath)
		if err != nil {
			return "", fmt.Errorf("resolve existing file: %w", err)
		}
	} else {
		if !errors.Is(statErr, os.ErrNotExist) {
			return "", fmt.Errorf("inspect file path: %w", statErr)
		}
		canonicalParent, parentErr := filepath.EvalSymlinks(filepath.Dir(absolutePath))
		if parentErr != nil {
			return "", fmt.Errorf("resolve file directory: %w", parentErr)
		}
		canonicalPath = filepath.Join(canonicalParent, filepath.Base(absolutePath))
	}
	relativePath, err := filepath.Rel(canonicalRoot, canonicalPath)
	if err != nil {
		return "", err
	}
	if relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(filepath.Separator)) {
		return "", errors.New("access denied: path is outside the requested project")
	}
	if err := validatePath(canonicalPath); err != nil {
		return "", err
	}
	return canonicalPath, nil
}

func decodeCodeFile(data []byte) (string, string, bool) {
	encoding := "utf-8"
	if bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}) {
		data = data[3:]
		encoding = "utf-8-bom"
	}
	if bytes.HasPrefix(data, []byte{0xff, 0xfe}) {
		return decodeUTF16(data[2:], binary.LittleEndian, "utf-16-le")
	}
	if bytes.HasPrefix(data, []byte{0xfe, 0xff}) {
		return decodeUTF16(data[2:], binary.BigEndian, "utf-16-be")
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", "", false
	}
	if !utf8.Valid(data) {
		return "", "", false
	}
	return string(data), encoding, true
}

func decodeUTF16(data []byte, byteOrder binary.ByteOrder, encoding string) (string, string, bool) {
	if len(data)%2 != 0 {
		return "", "", false
	}
	codeUnits := make([]uint16, len(data)/2)
	for index := range codeUnits {
		codeUnits[index] = byteOrder.Uint16(data[index*2:])
	}
	return string(utf16.Decode(codeUnits)), encoding, true
}

func encodeCodeFile(content, encoding string) []byte {
	switch encoding {
	case "utf-8-bom":
		return append([]byte{0xef, 0xbb, 0xbf}, []byte(content)...)
	case "utf-16-le":
		return encodeUTF16(content, binary.LittleEndian, []byte{0xff, 0xfe})
	case "utf-16-be":
		return encodeUTF16(content, binary.BigEndian, []byte{0xfe, 0xff})
	default:
		return []byte(content)
	}
}

func encodeUTF16(content string, byteOrder binary.ByteOrder, prefix []byte) []byte {
	codeUnits := utf16.Encode([]rune(content))
	data := make([]byte, len(prefix)+(len(codeUnits)*2))
	copy(data, prefix)
	for index, codeUnit := range codeUnits {
		byteOrder.PutUint16(data[len(prefix)+(index*2):], codeUnit)
	}
	return data
}

func detectLineEnding(content string) string {
	if strings.Contains(content, "\r\n") {
		return "CRLF"
	}
	return "LF"
}

func codeContentIdentity(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func findCodeSearchMatch(content, query string) (int, string, bool) {
	for index, line := range strings.Split(content, "\n") {
		if strings.Contains(strings.ToLower(line), query) {
			return index + 1, strings.TrimSpace(line), true
		}
	}
	return 0, "", false
}
