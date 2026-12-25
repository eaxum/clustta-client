package settings

import (
	"clustta/internal/auth_service"
	"clustta/internal/compatibility"
	"clustta/internal/server/models"
	"clustta/internal/studio_service"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/zalando/go-keyring"
)

var (
	activeProjectWorkingDir   string
	activeProjectWorkingDirMu sync.RWMutex
)

const directoryPermissions os.FileMode = 0o755

func prepareDirectory(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("directory path cannot be empty")
	}
	if err := os.MkdirAll(path, directoryPermissions); err != nil {
		return fmt.Errorf("create directory %s: %w", path, err)
	}
	return nil
}

func prepareDirectoryBookmark(path string) ([]byte, error) {
	if err := prepareDirectory(path); err != nil {
		return nil, err
	}
	if runtime.GOOS != "darwin" {
		return nil, nil
	}

	bookmarkData, err := CreateBookmarkFromPath(path)
	if err != nil {
		return nil, fmt.Errorf("create security-scoped bookmark for %s: %w", path, err)
	}
	return bookmarkData, nil
}

// SetActiveProjectWorkingDir registers the current project's working directory as an allowed path.
func SetActiveProjectWorkingDir(path string) {
	cleaned, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return
	}
	activeProjectWorkingDirMu.Lock()
	defer activeProjectWorkingDirMu.Unlock()
	activeProjectWorkingDir = strings.ToLower(cleaned)
}

// flexBool tolerates legacy persisted values where Studio.active was a string ("", "0", "false", "1", "true").
// It always marshals back as a real JSON boolean.
type flexBool bool

func (b *flexBool) UnmarshalJSON(data []byte) error {
	if len(data) == 0 || string(data) == "null" {
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		switch strings.ToLower(s) {
		case "1", "true":
			*b = true
		default:
			*b = false
		}
		return nil
	}
	var v bool
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*b = flexBool(v)
	return nil
}

func (b flexBool) MarshalJSON() ([]byte, error) {
	return json.Marshal(bool(b))
}

type Studio struct {
	Id            string                            `json:"id"`
	Name          string                            `json:"name"`
	Active        flexBool                          `json:"active"`
	AltUrl        string                            `json:"alt_url"`
	Url           string                            `json:"url"`
	Usage         string                            `json:"usage"`
	HostingMode   string                            `json:"hosting_mode"`
	OwnerId       string                            `json:"owner_id,omitempty"`
	HasLogo       bool                              `json:"has_logo"`
	LogoMTime     int64                             `json:"logo_mtime"`
	ProjectSchema string                            `json:"project_schema"`
	API           compatibility.APIInfo             `json:"api"`
	Capabilities  studio_service.StudioCapabilities `json:"capabilities"`
	Users         []models.StudioUserInfo
}

type ProjectLocation struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Path       string   `json:"path"`
	Bookmark   []byte   `json:"bookmark,omitempty"`
	IsDefault  bool     `json:"is_default"`
	ProjectIDs []string `json:"project_ids"`
}

// IntegrationCredential stores user credentials for external integrations.
// Stored per user locally, keyed by "projectId_integrationId".
type IntegrationCredential struct {
	IntegrationId string `json:"integration_id"`
	UserId        string `json:"user_id"`
	UserName      string `json:"user_name"`
	UserEmail     string `json:"user_email"`
	AccessToken   string `json:"access_token"`
	RefreshToken  string `json:"refresh_token"`
	ExpiresAt     int64  `json:"expires_at"`
	ApiUrl        string `json:"api_url"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

type CodeEditorSessionClassification struct {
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

type CodeEditorSessionDocument struct {
	Path           string                          `json:"path"`
	Name           string                          `json:"name"`
	Classification CodeEditorSessionClassification `json:"classification"`
}

type CodeEditorSession struct {
	Documents  []CodeEditorSessionDocument `json:"documents"`
	ActivePath string                      `json:"active_path"`
}

type CodeEditorPreferences struct {
	TabSize      int    `json:"tab_size"`
	InsertSpaces bool   `json:"insert_spaces"`
	WordWrap     string `json:"word_wrap"`
	FontSize     int    `json:"font_size"`
}

const (
	StartupViewDashboard    = "dashboard"
	StartupViewRecentStudio = "recent_studio"
	maxRecentFiles          = 20
	maxStarredItems         = 50
)

type PinnedProjectEntry struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Icon       string `json:"icon,omitempty"`
	URI        string `json:"uri,omitempty"`
	StudioName string `json:"studio_name"`
	StudioID   string `json:"studio_id,omitempty"`
	HasRemote  bool   `json:"has_remote,omitempty"`
}

type RecentProjectEntry struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Icon       string `json:"icon,omitempty"`
	URI        string `json:"uri,omitempty"`
	StudioName string `json:"studio_name"`
	StudioID   string `json:"studio_id,omitempty"`
	HasRemote  bool   `json:"has_remote,omitempty"`
	OpenedAt   string `json:"opened_at"`
}

type RecentFileEntry struct {
	ID          string `json:"id"`
	ItemType    string `json:"item_type"`
	StudioID    string `json:"studio_id"`
	StudioName  string `json:"studio_name"`
	ProjectID   string `json:"project_id"`
	ProjectName string `json:"project_name"`
	Name        string `json:"name"`
	LocalPath   string `json:"local_path"`
	RemoteURI   string `json:"remote_uri"`
	OpenedAt    string `json:"opened_at"`
}

type Settings struct {
	IconScheme             string                 `json:"icon_scheme"`
	Theme                  string                 `json:"theme"`
	ThemeTint              string                 `json:"theme_tint"`
	CornerStyle            string                 `json:"corner_style,omitempty"`
	InterfaceFont          string                 `json:"interface_font,omitempty"`
	InterfaceTextSize      int                    `json:"interface_text_size,omitempty"`
	Language               string                 `json:"language"` // User's language preference (e.g., "en", "es", "fr")
	EulaAccepted           bool                   `json:"eula_accepted"`
	ProjectGridView        bool                   `json:"project_grid_view"`
	DefaultViewMode        string                 `json:"default_view_mode"`
	UntrackedVisibility    *bool                  `json:"untracked_visibility,omitempty"`
	ShowUntrackedProjects  bool                   `json:"show_untracked_projects"`
	ShowTypeIcons          *bool                  `json:"show_type_icons,omitempty"`
	ShowFileTypeIcons      *bool                  `json:"show_file_type_icons,omitempty"`
	OpenTextFilesInClustta *bool                  `json:"open_text_files_in_clustta,omitempty"`
	CodeEditorPreferences  *CodeEditorPreferences `json:"code_editor_preferences,omitempty"`

	ProjectsDir         string `json:"projects_dir"`
	ProjectsDirBookmark []byte `json:"projects_dir_bookmark,omitempty"`

	SharedProjectsDir         string `json:"shared_projects_dir"`
	SharedProjectsDirBookmark []byte `json:"shared_projects_dir_bookmark,omitempty"`

	WorkingDir         string `json:"working_dir,omitempty"`          // Deprecated: Use ProjectLocations instead
	WorkingDirBookmark []byte `json:"working_dir_bookmark,omitempty"` // Deprecated: Use ProjectLocations instead

	ProjectLocations  []ProjectLocation `json:"project_locations"`
	DefaultLocationID string            `json:"default_location_id"`

	SyncAfterCheckpoint   bool   `json:"sync_after_checkpoint"`
	UseUpdateSync         bool   `json:"use_update_sync"`
	MetadataOnlyStorage   bool   `json:"metadata_only_storage"`
	OverwriteDroppedFiles *bool  `json:"overwrite_dropped_files,omitempty"`
	BridgeEnabled         bool   `json:"bridge_enabled"`
	MinimizeOnClose       *bool  `json:"minimize_on_close,omitempty"`
	MotionPreference      string `json:"motion_preference,omitempty"`

	AgentAutoApproveDestructive bool `json:"agent_auto_approve_destructive"`

	AgentProviderModels map[string]string `json:"agent_provider_models,omitempty"`

	PinnedProjects       map[string][]string              `json:"pinned_projects"`
	PinnedProjectEntries []PinnedProjectEntry             `json:"pinned_project_entries,omitempty"`
	RecentProjects       map[string][]string              `json:"recent_projects"`
	RecentProjectEntries []RecentProjectEntry             `json:"recent_project_entries,omitempty"`
	Studios              []Studio                         `json:"studios"`
	WorkSpaces           map[string][]interface{}         `json:"workspaces"`
	CodeEditorSessions   map[string]CodeEditorSession     `json:"code_editor_sessions,omitempty"`
	DependencyPresets    map[string][]interface{}         `json:"dependency_presets"`
	IgnoreListPresets    map[string][]string              `json:"ignore_list_presets"`
	IntegrationCreds     map[string]IntegrationCredential `json:"integration_credentials"`
	LastStudio           string                           `json:"last_studio"`
	CurrentVersion       string                           `json:"current_version"`
	StartupView          string                           `json:"startup_view,omitempty"`
	RecentFiles          []RecentFileEntry                `json:"recent_files,omitempty"`
	StarredItems         []RecentFileEntry                `json:"favorite_items,omitempty"`
}

const (
	viewModeColumns = "columns"
	viewModeGrid    = "grid"
	viewModeKanban  = "kanban"
	viewModeList    = "list"

	motionPreferenceSystem     = "system"
	motionPreferenceOn         = "on"
	motionPreferenceOff        = "off"
	interfaceFontSora          = "sora"
	interfaceFontInter         = "inter"
	interfaceFontJetBrainsMono = "jetbrains-mono"
	interfaceFontSourGummy     = "sour-gummy"
	defaultInterfaceFont       = interfaceFontSora

	defaultInterfaceTextSize = 13
	minimumInterfaceTextSize = 13
	maximumInterfaceTextSize = 15
)

func migrateViewModes(settings *Settings, legacyUseGrid *bool) bool {
	defaultViewMode := normalizeViewMode(settings.DefaultViewMode)
	if settings.DefaultViewMode == "" && legacyUseGrid != nil && *legacyUseGrid {
		defaultViewMode = viewModeGrid
	}

	changed := settings.DefaultViewMode != defaultViewMode || legacyUseGrid != nil
	settings.DefaultViewMode = defaultViewMode

	for _, workspaces := range settings.WorkSpaces {
		for _, workspaceData := range workspaces {
			workspace, ok := workspaceData.(map[string]interface{})
			if !ok {
				continue
			}
			storedMode, exists := workspace["viewMode"]
			if !exists {
				continue
			}
			viewMode, ok := storedMode.(string)
			normalizedMode := normalizeViewMode(viewMode)
			if ok && viewMode == normalizedMode {
				continue
			}
			workspace["viewMode"] = normalizedMode
			changed = true
		}
	}

	return changed
}

func normalizeViewMode(viewMode string) string {
	switch viewMode {
	case viewModeColumns, viewModeGrid, viewModeKanban:
		return viewMode
	default:
		return viewModeList
	}
}

// migrateLocationIDsToUUID rewrites any legacy non-UUID project location IDs
// to UUIDs and updates DefaultLocationID to match. Returns true if any change
// was made.
func migrateLocationIDsToUUID(settings *Settings) bool {
	changed := false
	idRemap := make(map[string]string)
	for i := range settings.ProjectLocations {
		loc := &settings.ProjectLocations[i]
		if _, err := uuid.Parse(loc.ID); err == nil {
			continue
		}
		oldID := loc.ID
		newID := uuid.NewString()
		loc.ID = newID
		idRemap[oldID] = newID
		changed = true
	}
	if newDefault, ok := idRemap[settings.DefaultLocationID]; ok {
		settings.DefaultLocationID = newDefault
		changed = true
	}
	return changed
}

func GetUserDirectory() (string, error) {
	currentUser, err := user.Current()
	if err != nil {
		return "", fmt.Errorf("failed to get current user: %w", err)
	}

	homeDir := currentUser.HomeDir
	if homeDir == "" {
		return "", fmt.Errorf("user home directory is empty")
	}

	// Normalize path separators and ensure trailing slash
	homeDir = strings.ReplaceAll(homeDir, "\\", "/")
	if !strings.HasSuffix(homeDir, "/") {
		homeDir += "/"
	}

	return homeDir, nil
}

func extractUsername(rawUsername string) string {

	if runtime.GOOS == "windows" {
		for i := len(rawUsername) - 1; i >= 0; i-- {
			if rawUsername[i] == '\\' {
				return rawUsername[i+1:]
			}
		}
	}
	return rawUsername
}

func GetUsername() (string, error) {
	currentUser, err := user.Current()
	if err != nil {
		return "", fmt.Errorf("failed to get current user: %w", err)
	}

	return extractUsername(currentUser.Username), nil
}

func GetEulaAccepted() (bool, error) {
	settings, err := loadUserSettings(keyEulaAccepted)
	if err != nil {
		return false, err
	}
	return settings.EulaAccepted, nil
}

func SetEulaAccepted(eulaAccepted bool) error {
	return updateUserSettings([]string{keyEulaAccepted}, func(settings *Settings) error {
		settings.EulaAccepted = eulaAccepted
		return nil
	})
}

func GetCurrentVersion() (string, error) {
	settings, err := loadUserSettings(keyCurrentVersion)
	if err != nil {
		return "", err
	}
	return settings.CurrentVersion, nil
}

func SetCurrentVersion(versionNumber string) error {
	return updateUserSettings([]string{keyCurrentVersion}, func(settings *Settings) error {
		settings.CurrentVersion = versionNumber
		return nil
	})
}

// StartupPreferences bundles local UI preferences read during desktop startup.
type StartupPreferences struct {
	DefaultViewMode        string `json:"default_view_mode"`
	ShowUntracked          bool   `json:"show_untracked"`
	IconScheme             string `json:"icon_scheme"`
	ProjectGridView        bool   `json:"project_grid_view"`
	ShowUntrackedProjects  bool   `json:"show_untracked_projects"`
	LastStudio             string `json:"last_studio"`
	Theme                  string `json:"theme"`
	ThemeTint              string `json:"theme_tint"`
	CornerStyle            string `json:"corner_style"`
	StartupView            string `json:"startup_view"`
	InterfaceFont          string `json:"interface_font"`
	InterfaceTextSize      int    `json:"interface_text_size"`
	MotionPreference       string `json:"motion_preference"`
	ShowTypeIcons          bool   `json:"show_type_icons"`
	ShowFileTypeIcons      bool   `json:"show_file_type_icons"`
	OverwriteDroppedFiles  bool   `json:"overwrite_dropped_files"`
	OpenTextFilesInClustta bool   `json:"open_text_files_in_clustta"`
	ProjectDirectory       string `json:"project_directory"`
}

// GetStartupPreferences reads startup UI preferences in a single SQLite query.
func GetStartupPreferences() (StartupPreferences, error) {
	defaults := StartupPreferences{
		DefaultViewMode:       viewModeList,
		ShowUntracked:         true,
		IconScheme:            "solid",
		ProjectGridView:       true,
		ShowUntrackedProjects: true,
		Theme:                 "dark",
		ThemeTint:             "neutral",
		CornerStyle:           defaultCornerStyle,
		StartupView:           StartupViewDashboard,
		InterfaceFont:         defaultInterfaceFont,
		InterfaceTextSize:     defaultInterfaceTextSize,
		MotionPreference:      motionPreferenceSystem,
		ShowTypeIcons:         true,
		ShowFileTypeIcons:     true,
	}
	settings, err := loadUserSettings(
		keyDefaultViewMode,
		keyUntrackedVisibility,
		keyIconScheme,
		keyProjectGridView,
		keyShowUntrackedProjects,
		keyLastStudio,
		keyTheme,
		keyThemeTint,
		keyCornerStyle,
		keyStartupView,
		keyInterfaceFont,
		keyInterfaceTextSize,
		keyMotionPreference,
		keyShowTypeIcons,
		keyShowFileTypeIcons,
		keyOverwriteDroppedFiles,
		keyOpenTextFilesInClustta,
		keyProjectsDir,
		keyProjectsDirBookmark,
	)
	if err != nil {
		return defaults, err
	}
	prefs := defaults
	if settings.DefaultViewMode != "" {
		prefs.DefaultViewMode = settings.DefaultViewMode
	}
	if settings.UntrackedVisibility != nil {
		prefs.ShowUntracked = *settings.UntrackedVisibility
	}
	if settings.IconScheme != "" {
		prefs.IconScheme = settings.IconScheme
	}
	prefs.ProjectGridView = settings.ProjectGridView
	prefs.ShowUntrackedProjects = settings.ShowUntrackedProjects
	prefs.LastStudio = settings.LastStudio
	if settings.Theme != "" {
		prefs.Theme = settings.Theme
	}
	if settings.ThemeTint != "" {
		prefs.ThemeTint = settings.ThemeTint
	}
	if isValidCornerStyle(settings.CornerStyle) {
		prefs.CornerStyle = settings.CornerStyle
	}
	if settings.StartupView == StartupViewRecentStudio {
		prefs.StartupView = StartupViewRecentStudio
	}
	if isValidInterfaceFont(settings.InterfaceFont) {
		prefs.InterfaceFont = settings.InterfaceFont
	}
	if isValidInterfaceTextSize(settings.InterfaceTextSize) {
		prefs.InterfaceTextSize = settings.InterfaceTextSize
	}
	if isValidMotionPreference(settings.MotionPreference) {
		prefs.MotionPreference = settings.MotionPreference
	}
	if settings.ShowTypeIcons != nil {
		prefs.ShowTypeIcons = *settings.ShowTypeIcons
	}
	if settings.ShowFileTypeIcons != nil {
		prefs.ShowFileTypeIcons = *settings.ShowFileTypeIcons
	}
	if settings.OverwriteDroppedFiles != nil {
		prefs.OverwriteDroppedFiles = *settings.OverwriteDroppedFiles
	}
	if settings.OpenTextFilesInClustta != nil {
		prefs.OpenTextFilesInClustta = *settings.OpenTextFilesInClustta
	}
	prefs.ProjectDirectory = resolveProjectDirectorySetting(settings)
	return prefs, nil
}

func resolveProjectDirectorySetting(settings Settings) string {
	if runtime.GOOS == "darwin" {
		if len(settings.ProjectsDirBookmark) > 0 && !IsBookmarkStale(settings.ProjectsDirBookmark) {
			resolvedPath, err := ResolveBookmark(settings.ProjectsDirBookmark)
			if err == nil {
				if _, err := os.Stat(resolvedPath); err == nil {
					return resolvedPath
				}
			}
			log.Printf("Failed to resolve projects directory bookmark, falling back to stored path: %v", err)
		}
	}
	return settings.ProjectsDir
}

func GetLastStudio() (string, error) {
	settings, err := loadUserSettings(keyLastStudio)
	if err != nil {
		return "", err
	}
	return settings.LastStudio, nil
}

func SetLastStudio(name string) error {
	return updateUserSettings([]string{keyLastStudio}, func(settings *Settings) error {
		settings.LastStudio = name
		return nil
	})
}

func ClearLastStudio() error {
	return updateUserSettings([]string{keyLastStudio}, func(settings *Settings) error {
		settings.LastStudio = ""
		return nil
	})
}

func GetIconScheme() (string, error) {
	settings, err := loadUserSettings(keyIconScheme)
	if err != nil {
		return "", err
	}
	if settings.IconScheme == "" {
		settings.IconScheme = "solid"
	}
	return settings.IconScheme, nil
}

func SetIconScheme(iconScheme string) error {
	return updateUserSettings([]string{keyIconScheme}, func(settings *Settings) error {
		settings.IconScheme = iconScheme
		return nil
	})
}

func GetTheme() (string, error) {
	settings, err := loadUserSettings(keyTheme)
	if err != nil {
		return "", err
	}
	if settings.Theme == "" {
		settings.Theme = "dark"
	}
	return settings.Theme, nil
}

func SetTheme(theme string) error {
	return updateUserSettings([]string{keyTheme}, func(settings *Settings) error {
		settings.Theme = theme
		return nil
	})
}

// GetThemeTint returns the current theme tint name, defaulting to "neutral".
func GetThemeTint() (string, error) {
	settings, err := loadUserSettings(keyThemeTint)
	if err != nil {
		return "", err
	}
	if settings.ThemeTint == "" {
		settings.ThemeTint = "neutral"
	}
	return settings.ThemeTint, nil
}

// SetThemeTint persists the chosen theme tint.
func SetThemeTint(tint string) error {
	return updateUserSettings([]string{keyThemeTint}, func(settings *Settings) error {
		settings.ThemeTint = tint
		return nil
	})
}

const (
	defaultCornerStyle = "rounded"
	cornerStyleSquare  = "square"
)

func isValidCornerStyle(style string) bool {
	return style == defaultCornerStyle || style == cornerStyleSquare
}

// GetCornerStyle returns the user's interface edge style, defaulting to "rounded".
func GetCornerStyle() (string, error) {
	settings, err := loadUserSettings(keyCornerStyle)
	if err != nil {
		return defaultCornerStyle, err
	}
	if !isValidCornerStyle(settings.CornerStyle) {
		return defaultCornerStyle, nil
	}
	return settings.CornerStyle, nil
}

// SetCornerStyle persists the selected interface edge style.
func SetCornerStyle(style string) error {
	if !isValidCornerStyle(style) {
		return fmt.Errorf("unsupported corner style %q", style)
	}
	return updateUserSettings([]string{keyCornerStyle}, func(settings *Settings) error {
		settings.CornerStyle = style
		return nil
	})
}

// GetInterfaceFont returns the selected interface font.
func GetInterfaceFont() (string, error) {
	settings, err := loadUserSettings(keyInterfaceFont)
	if err != nil {
		return defaultInterfaceFont, err
	}
	if !isValidInterfaceFont(settings.InterfaceFont) {
		return defaultInterfaceFont, nil
	}
	return settings.InterfaceFont, nil
}

// SetInterfaceFont persists the selected interface font.
func SetInterfaceFont(font string) error {
	if !isValidInterfaceFont(font) {
		return fmt.Errorf("unsupported interface font %q", font)
	}
	return updateUserSettings([]string{keyInterfaceFont}, func(settings *Settings) error {
		settings.InterfaceFont = font
		return nil
	})
}

func isValidInterfaceFont(font string) bool {
	return font == interfaceFontSora ||
		font == interfaceFontInter ||
		font == interfaceFontJetBrainsMono ||
		font == interfaceFontSourGummy
}

// GetInterfaceTextSize returns the interface text size in pixels.
func GetInterfaceTextSize() (int, error) {
	settings, err := loadUserSettings(keyInterfaceTextSize)
	if err != nil {
		return defaultInterfaceTextSize, err
	}
	if !isValidInterfaceTextSize(settings.InterfaceTextSize) {
		return defaultInterfaceTextSize, nil
	}
	return settings.InterfaceTextSize, nil
}

// SetInterfaceTextSize persists the interface text size in pixels.
func SetInterfaceTextSize(size int) error {
	if !isValidInterfaceTextSize(size) {
		return fmt.Errorf("interface text size must be between %d and %d pixels", minimumInterfaceTextSize, maximumInterfaceTextSize)
	}
	return updateUserSettings([]string{keyInterfaceTextSize}, func(settings *Settings) error {
		settings.InterfaceTextSize = size
		return nil
	})
}

func isValidInterfaceTextSize(size int) bool {
	return size >= minimumInterfaceTextSize && size <= maximumInterfaceTextSize
}

// GetLanguage returns the user's language preference or defaults to "en".
func GetLanguage() (string, error) {
	settings, err := loadUserSettings(keyLanguage)
	if err != nil {
		return "", err
	}
	if settings.Language == "" {
		settings.Language = "en"
	}
	return settings.Language, nil
}

// SetLanguage updates the user's language preference.
func SetLanguage(language string) error {
	return updateUserSettings([]string{keyLanguage}, func(settings *Settings) error {
		settings.Language = language
		return nil
	})
}

// GetDefaultViewMode retrieves the default view mode setting.
// Returns "list", "grid", "kanban", or "columns".
func GetDefaultViewMode() (string, error) {
	settings, err := loadUserSettings(keyDefaultViewMode)
	if err != nil {
		return viewModeList, err
	}
	return settings.DefaultViewMode, nil
}

// SetDefaultViewMode sets the default view mode.
func SetDefaultViewMode(viewMode string) error {
	if normalizeViewMode(viewMode) != viewMode {
		return fmt.Errorf("invalid view mode %q", viewMode)
	}
	return updateUserSettings([]string{keyDefaultViewMode}, func(settings *Settings) error {
		settings.DefaultViewMode = viewMode
		return nil
	})
}

// GetUntrackedVisibility returns whether untracked items are visible in the browser.
// Defaults to true if not set.
func GetUntrackedVisibility() (bool, error) {
	settings, err := loadUserSettings(keyUntrackedVisibility)
	if err != nil {
		return true, err
	}
	if settings.UntrackedVisibility == nil {
		return true, nil
	}
	return *settings.UntrackedVisibility, nil
}

// SetUntrackedVisibility sets whether untracked items are visible in the browser.
func SetUntrackedVisibility(enabled bool) error {
	return updateUserSettings([]string{keyUntrackedVisibility}, func(settings *Settings) error {
		settings.UntrackedVisibility = &enabled
		return nil
	})
}

// GetSyncAfterCheckpoint returns whether auto-sync after checkpoint is enabled.
// Defaults to false if not set.
func GetSyncAfterCheckpoint() (bool, error) {
	settings, err := loadUserSettings(keySyncAfterCheckpoint)
	if err != nil {
		return false, err
	}
	return settings.SyncAfterCheckpoint, nil
}

// SetSyncAfterCheckpoint sets the auto-sync after checkpoint preference.
func SetSyncAfterCheckpoint(enabled bool) error {
	return updateUserSettings([]string{keySyncAfterCheckpoint}, func(settings *Settings) error {
		settings.SyncAfterCheckpoint = enabled
		return nil
	})
}

// GetUseUpdateSync returns whether the experimental non-destructive update
// sync is enabled. Defaults to false.
func GetUseUpdateSync() (bool, error) {
	settings, err := loadUserSettings(keyUseUpdateSync)
	if err != nil {
		return false, err
	}
	return settings.UseUpdateSync, nil
}

// SetUseUpdateSync sets whether the experimental non-destructive update sync
// is enabled in place of the destructive pull during polling.
func SetUseUpdateSync(enabled bool) error {
	return updateUserSettings([]string{keyUseUpdateSync}, func(settings *Settings) error {
		settings.UseUpdateSync = enabled
		return nil
	})
}

// GetMetadataOnlyStorage returns whether downloaded and uploaded chunks are discarded.
// Defaults to false.
func GetMetadataOnlyStorage() (bool, error) {
	settings, err := loadUserSettings(keyMetadataOnlyStorage)
	if err != nil {
		return false, err
	}
	return settings.MetadataOnlyStorage, nil
}

// SetMetadataOnlyStorage sets whether downloaded and uploaded chunks are discarded.
func SetMetadataOnlyStorage(enabled bool) error {
	return updateUserSettings([]string{keyMetadataOnlyStorage}, func(settings *Settings) error {
		settings.MetadataOnlyStorage = enabled
		return nil
	})
}

// GetOverwriteDroppedFiles returns whether OS file drops overwrite matching files.
// Defaults to true to preserve the current experimental drop behavior.
func GetOverwriteDroppedFiles() (bool, error) {
	settings, err := loadUserSettings(keyOverwriteDroppedFiles)
	if err != nil {
		return true, err
	}
	if settings.OverwriteDroppedFiles == nil {
		return false, nil
	}
	return *settings.OverwriteDroppedFiles, nil
}

// SetOverwriteDroppedFiles sets whether OS file drops overwrite matching files.
func SetOverwriteDroppedFiles(enabled bool) error {
	return updateUserSettings([]string{keyOverwriteDroppedFiles}, func(settings *Settings) error {
		settings.OverwriteDroppedFiles = &enabled
		return nil
	})
}

// GetMinimizeOnClose returns whether the app should minimize to tray on close.
// Defaults to true if not explicitly set.
func GetMinimizeOnClose() (bool, error) {
	settings, err := loadUserSettings(keyMinimizeOnClose)
	if err != nil {
		return true, err
	}
	if settings.MinimizeOnClose == nil {
		return true, nil
	}
	return *settings.MinimizeOnClose, nil
}

// SetMinimizeOnClose sets the minimize-to-tray on close preference.
func SetMinimizeOnClose(enabled bool) error {
	return updateUserSettings([]string{keyMinimizeOnClose}, func(settings *Settings) error {
		settings.MinimizeOnClose = &enabled
		return nil
	})
}

// GetMotionPreference returns the user's interface motion preference.
func GetMotionPreference() (string, error) {
	settings, err := loadUserSettings(keyMotionPreference)
	if err != nil {
		return motionPreferenceSystem, err
	}
	if !isValidMotionPreference(settings.MotionPreference) {
		return motionPreferenceSystem, nil
	}
	return settings.MotionPreference, nil
}

// SetMotionPreference sets the user's interface motion preference.
func SetMotionPreference(preference string) error {
	if !isValidMotionPreference(preference) {
		return fmt.Errorf("invalid motion preference: %s", preference)
	}
	return updateUserSettings([]string{keyMotionPreference}, func(settings *Settings) error {
		settings.MotionPreference = preference
		return nil
	})
}

func isValidMotionPreference(preference string) bool {
	switch preference {
	case motionPreferenceSystem, motionPreferenceOn, motionPreferenceOff:
		return true
	default:
		return false
	}
}

// GetBridgeEnabled returns whether the bridge HTTP server is enabled.
// Defaults to false if not set.
func GetBridgeEnabled() (bool, error) {
	settings, err := loadUserSettings(keyBridgeEnabled)
	if err != nil {
		return false, err
	}
	return settings.BridgeEnabled, nil
}

// SetBridgeEnabled sets the bridge HTTP server enabled preference.
func SetBridgeEnabled(enabled bool) error {
	return updateUserSettings([]string{keyBridgeEnabled}, func(settings *Settings) error {
		settings.BridgeEnabled = enabled
		return nil
	})
}

// GetAgentAutoApproveDestructive returns whether the agent should skip approval
// prompts for destructive tool calls. Defaults to false.
func GetAgentAutoApproveDestructive() (bool, error) {
	settings, err := loadUserSettings(keyAgentAutoApproveDestructive)
	if err != nil {
		return false, err
	}
	return settings.AgentAutoApproveDestructive, nil
}

// SetAgentAutoApproveDestructive sets the auto-approve preference for the agent.
func SetAgentAutoApproveDestructive(enabled bool) error {
	return updateUserSettings([]string{keyAgentAutoApproveDestructive}, func(settings *Settings) error {
		settings.AgentAutoApproveDestructive = enabled
		return nil
	})
}

// GetAgentModel returns the user-selected model for the given provider.
// Returns empty string if no override is set (caller should fall back to provider default).
func GetAgentModel(provider string) (string, error) {
	settings, err := loadUserSettings(keyAgentProviderModels)
	if err != nil {
		return "", err
	}
	if settings.AgentProviderModels == nil {
		return "", nil
	}
	return settings.AgentProviderModels[provider], nil
}

// SetAgentModel persists the selected model for the given provider.
// Pass an empty model string to clear the override.
func SetAgentModel(provider, model string) error {
	if provider == "" {
		return fmt.Errorf("provider cannot be empty")
	}
	return updateUserSettings([]string{keyAgentProviderModels}, func(settings *Settings) error {
		if settings.AgentProviderModels == nil {
			settings.AgentProviderModels = map[string]string{}
		}
		if model == "" {
			delete(settings.AgentProviderModels, provider)
		} else {
			settings.AgentProviderModels[provider] = model
		}
		return nil
	})
}

// GetShowTypeIcons returns whether type icons are shown in the browser.
// Defaults to true if not set.
func GetShowTypeIcons() (bool, error) {
	settings, err := loadUserSettings(keyShowTypeIcons)
	if err != nil {
		return true, err
	}
	if settings.ShowTypeIcons == nil {
		return true, nil
	}
	return *settings.ShowTypeIcons, nil
}

// SetShowTypeIcons sets the show type icons preference.
func SetShowTypeIcons(enabled bool) error {
	return updateUserSettings([]string{keyShowTypeIcons}, func(settings *Settings) error {
		settings.ShowTypeIcons = &enabled
		return nil
	})
}

// GetShowFileTypeIcons returns whether file type icons are shown in the browser.
// Defaults to true if not set.
func GetShowFileTypeIcons() (bool, error) {
	settings, err := loadUserSettings(keyShowFileTypeIcons)
	if err != nil {
		return true, err
	}
	if settings.ShowFileTypeIcons == nil {
		return true, nil
	}
	return *settings.ShowFileTypeIcons, nil
}

// SetShowFileTypeIcons sets the show file type icons preference.
func SetShowFileTypeIcons(enabled bool) error {
	return updateUserSettings([]string{keyShowFileTypeIcons}, func(settings *Settings) error {
		settings.ShowFileTypeIcons = &enabled
		return nil
	})
}

// GetOpenTextFilesInClustta returns whether text files open in Clustta by default.
func GetOpenTextFilesInClustta() (bool, error) {
	settings, err := loadUserSettings(keyOpenTextFilesInClustta)
	if err != nil {
		return false, err
	}
	if settings.OpenTextFilesInClustta == nil {
		return false, nil
	}
	return *settings.OpenTextFilesInClustta, nil
}

// SetOpenTextFilesInClustta sets the default text-file launch behavior.
func SetOpenTextFilesInClustta(enabled bool) error {
	return updateUserSettings([]string{keyOpenTextFilesInClustta}, func(settings *Settings) error {
		settings.OpenTextFilesInClustta = &enabled
		return nil
	})
}

// GetCodeEditorPreferences returns persisted source editor preferences.
func GetCodeEditorPreferences() (CodeEditorPreferences, error) {
	userSettings, err := loadUserSettings(keyCodeEditorPreferences)
	if err != nil {
		return CodeEditorPreferences{}, err
	}
	defaults := CodeEditorPreferences{TabSize: 4, InsertSpaces: true, WordWrap: "off", FontSize: 14}
	if userSettings.CodeEditorPreferences == nil {
		return defaults, nil
	}
	preferences := *userSettings.CodeEditorPreferences
	if preferences.TabSize < 1 || preferences.TabSize > 8 {
		preferences.TabSize = defaults.TabSize
	}
	if preferences.WordWrap != "on" && preferences.WordWrap != "off" {
		preferences.WordWrap = defaults.WordWrap
	}
	if preferences.FontSize < 10 || preferences.FontSize > 32 {
		preferences.FontSize = defaults.FontSize
	}
	return preferences, nil
}

// SetCodeEditorPreferences persists source editor preferences.
func SetCodeEditorPreferences(preferences CodeEditorPreferences) error {
	if preferences.TabSize < 1 || preferences.TabSize > 8 {
		return fmt.Errorf("code editor tab size must be between 1 and 8")
	}
	if preferences.WordWrap != "on" && preferences.WordWrap != "off" {
		return fmt.Errorf("code editor word wrap must be on or off")
	}
	if preferences.FontSize < 10 || preferences.FontSize > 32 {
		return fmt.Errorf("code editor font size must be between 10 and 32")
	}
	return updateUserSettings([]string{keyCodeEditorPreferences}, func(userSettings *Settings) error {
		userSettings.CodeEditorPreferences = &preferences
		return nil
	})
}

func contains(s, substr string) bool {
	return len(s) > 0 && len(substr) > 0 && (len(s) >= len(substr)) && (s == substr || len(s) > len(substr) && (s[0:len(substr)] == substr || s[len(s)-len(substr):] == substr || containsMiddle(s, substr)))
}

func containsMiddle(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// InitializeBookmarks should be called at app startup to resolve all stored bookmarks
func InitializeBookmarks() error {
	settings, err := loadUserSettings(keyProjectsDirBookmark, keySharedProjectsDirBookmark, keyWorkingDirBookmark, keyProjectLocations)
	if err != nil {
		return fmt.Errorf("failed to load settings: %w", err)
	}

	var errors []error

	// Initialize Projects Directory bookmark
	if len(settings.ProjectsDirBookmark) > 0 {
		if IsBookmarkStale(settings.ProjectsDirBookmark) {
			log.Printf("Projects directory bookmark is stale, will need reselection")
		} else {
			resolvedPath, err := ResolveBookmark(settings.ProjectsDirBookmark)
			if err != nil {
				log.Printf("Failed to resolve projects directory bookmark: %v", err)
				errors = append(errors, fmt.Errorf("projects directory bookmark resolution failed: %w", err))
			} else {
				log.Printf("Successfully resolved projects directory bookmark: %s", resolvedPath)
			}
		}
	}

	// Initialize Shared Projects Directory bookmark
	if len(settings.SharedProjectsDirBookmark) > 0 {
		if IsBookmarkStale(settings.SharedProjectsDirBookmark) {
			log.Printf("Shared projects directory bookmark is stale, will need reselection")
		} else {
			resolvedPath, err := ResolveBookmark(settings.SharedProjectsDirBookmark)
			if err != nil {
				log.Printf("Failed to resolve shared projects directory bookmark: %v", err)
				errors = append(errors, fmt.Errorf("shared projects directory bookmark resolution failed: %w", err))
			} else {
				log.Printf("Successfully resolved shared projects directory bookmark: %s", resolvedPath)
			}
		}
	}

	// Initialize Working Directory bookmark
	if len(settings.WorkingDirBookmark) > 0 {
		if IsBookmarkStale(settings.WorkingDirBookmark) {
			log.Printf("Working directory bookmark is stale, will need reselection")
		} else {
			resolvedPath, err := ResolveBookmark(settings.WorkingDirBookmark)
			if err != nil {
				log.Printf("Failed to resolve working directory bookmark: %v", err)
				errors = append(errors, fmt.Errorf("working directory bookmark resolution failed: %w", err))
			} else {
				log.Printf("Successfully resolved working directory bookmark: %s", resolvedPath)
			}
		}
	}

	for _, location := range settings.ProjectLocations {
		if len(location.Bookmark) == 0 || IsBookmarkStale(location.Bookmark) {
			continue
		}
		if _, err := ResolveBookmark(location.Bookmark); err != nil {
			errors = append(errors, fmt.Errorf("project location %s bookmark resolution failed: %w", location.Name, err))
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("bookmark initialization had %d errors: %v", len(errors), errors)
	}

	return nil
}

func GetProjectDirectory() (string, error) {
	settings, err := loadUserSettings(keyProjectsDir, keyProjectsDirBookmark)
	if err != nil {
		return "", err
	}

	if runtime.GOOS == "darwin" {
		if len(settings.ProjectsDirBookmark) > 0 && !IsBookmarkStale(settings.ProjectsDirBookmark) {
			resolvedPath, err := ResolveBookmark(settings.ProjectsDirBookmark)
			if err == nil {
				// Verify the resolved path still exists
				if _, err := os.Stat(resolvedPath); err == nil {
					return resolvedPath, nil
				}
			}
			log.Printf("Failed to resolve projects directory bookmark, falling back to stored path: %v", err)
		}
	}

	return settings.ProjectsDir, nil
}

func SetProjectDirectory(dir string) error {
	return updateUserSettings([]string{keyProjectsDir, keyProjectsDirBookmark}, func(settings *Settings) error {
		bookmarkData, err := prepareDirectoryBookmark(dir)
		if err != nil {
			return err
		}
		settings.ProjectsDirBookmark = bookmarkData
		settings.ProjectsDir = dir
		return nil
	})
}

func GetSharedProjectDirectory() (string, error) {
	settings, err := loadUserSettings(keySharedProjectsDir, keySharedProjectsDirBookmark)
	if err != nil {
		return "", err
	}

	if runtime.GOOS == "darwin" {
		if len(settings.SharedProjectsDirBookmark) > 0 && !IsBookmarkStale(settings.SharedProjectsDirBookmark) {
			resolvedPath, err := ResolveBookmark(settings.SharedProjectsDirBookmark)
			if err == nil {
				// Verify the resolved path still exists
				if _, err := os.Stat(resolvedPath); err == nil {
					return resolvedPath, nil
				}
			}
			log.Printf("Failed to resolve shared projects directory bookmark, falling back to stored path: %v", err)
		}
	}

	return settings.SharedProjectsDir, nil
}

func SetSharedProjectDirectory(dir string) error {
	return updateUserSettings([]string{keySharedProjectsDir, keySharedProjectsDirBookmark}, func(settings *Settings) error {
		bookmarkData, err := prepareDirectoryBookmark(dir)
		if err != nil {
			return err
		}
		settings.SharedProjectsDirBookmark = bookmarkData
		settings.SharedProjectsDir = dir

		return nil
	})
}

// GetWorkingDirectory returns the default location path (for backward compatibility)
// Deprecated: Use GetDefaultLocation() instead
func GetWorkingDirectory() (string, error) {
	defaultLoc, err := GetDefaultLocation()
	if err != nil {
		// Fallback to old behavior if no locations configured
		settings, err := loadUserSettings(keyWorkingDir, keyWorkingDirBookmark)
		if err != nil {
			return "", err
		}

		if runtime.GOOS == "darwin" {
			if len(settings.WorkingDirBookmark) > 0 && !IsBookmarkStale(settings.WorkingDirBookmark) {
				resolvedPath, err := ResolveBookmark(settings.WorkingDirBookmark)
				if err == nil {
					if _, err := os.Stat(resolvedPath); err == nil {
						return resolvedPath, nil
					}
				}
			}
		}

		return settings.WorkingDir, nil
	}
	return defaultLoc.Path, nil
}

// SetWorkingDirectory is deprecated but kept for compatibility during migration
// Deprecated: Use AddProjectLocation() and SetDefaultLocation() instead
func SetWorkingDirectory(dir string) error {
	return updateUserSettings([]string{keyDefaultLocationID, keyProjectLocations}, func(settings *Settings) error {
		if len(settings.ProjectLocations) == 0 {
			_, err := addProjectLocation(settings, "Default", dir)
			return err
		}
		location := settings.ProjectLocations[0]
		for _, candidate := range settings.ProjectLocations {
			if candidate.IsDefault {
				location = candidate
				break
			}
		}
		return updateProjectLocation(settings, location.ID, location.Name, dir)
	})
}

func ToggleProjectGridView() error {
	return updateUserSettings([]string{keyProjectGridView}, func(settings *Settings) error {
		settings.ProjectGridView = !settings.ProjectGridView
		return nil
	})
}

func IsProjectGridView() (bool, error) {
	settings, err := loadUserSettings(keyProjectGridView)
	if err != nil {
		return true, err
	}
	return settings.ProjectGridView, nil
}

func ToggleShowUntrackedProjects() error {
	return updateUserSettings([]string{keyShowUntrackedProjects}, func(settings *Settings) error {
		settings.ShowUntrackedProjects = !settings.ShowUntrackedProjects
		return nil
	})
}

func IsShowUntrackedProjects() (bool, error) {
	settings, err := loadUserSettings(keyShowUntrackedProjects)
	if err != nil {
		return true, err
	}
	return settings.ShowUntrackedProjects, nil
}

func GetPinnedProjects(studioName string) ([]string, error) {
	settings, err := loadUserSettings(keyPinnedProjects)
	if err != nil {
		return []string{}, err
	}
	projects, exists := settings.PinnedProjects[studioName]
	if !exists {
		return []string{}, nil
	}
	return projects, nil
}

func PinProject(studioName string, projectId string) ([]string, error) {
	return updateUserSettingsValue([]string{keyPinnedProjects}, []string{}, func(settings *Settings) ([]string, error) {
		if settings.PinnedProjects == nil {
			settings.PinnedProjects = make(map[string][]string)
		}

		if _, exists := settings.PinnedProjects[studioName]; !exists {
			settings.PinnedProjects[studioName] = []string{}
		}
		settings.PinnedProjects[studioName] = append(settings.PinnedProjects[studioName], projectId)
		return settings.PinnedProjects[studioName], nil
	})
}

func GetRecentProjects(studioName string) ([]string, error) {
	settings, err := loadUserSettings(keyRecentProjects)
	if err != nil {
		return []string{}, err
	}
	projects, exists := settings.RecentProjects[studioName]
	if !exists {
		return []string{}, nil
	}
	return projects, nil
}

func AddRecentProject(studioName, projectId string) ([]string, error) {
	return updateUserSettingsValue([]string{keyRecentProjects}, []string{}, func(settings *Settings) ([]string, error) {
		return recordRecentProjectID(settings, studioName, projectId), nil
	})
}

const maxRecentProjects = 10

func recordRecentProjectID(settings *Settings, studioName, projectID string) []string {
	if settings.RecentProjects == nil {
		settings.RecentProjects = make(map[string][]string)
	}
	recent := []string{projectID}
	for _, id := range settings.RecentProjects[studioName] {
		if id != projectID && len(recent) < maxRecentProjects {
			recent = append(recent, id)
		}
	}
	settings.RecentProjects[studioName] = recent
	return recent
}

func GetRecentProjectEntries() ([]RecentProjectEntry, error) {
	settings, err := loadUserSettings(keyRecentProjectEntries)
	return settings.RecentProjectEntries, err
}

func RecordRecentProject(entry RecentProjectEntry) ([]string, error) {
	if entry.ID == "" || entry.StudioName == "" {
		return nil, fmt.Errorf("project ID and studio name are required")
	}
	return updateUserSettingsValue([]string{keyRecentProjects, keyRecentProjectEntries}, []string{}, func(settings *Settings) ([]string, error) {
		entry.OpenedAt = time.Now().UTC().Format(time.RFC3339Nano)
		return recordRecentProjectEntry(settings, entry), nil
	})
}

func recordRecentProjectEntry(settings *Settings, entry RecentProjectEntry) []string {
	entries := []RecentProjectEntry{entry}
	for _, existing := range settings.RecentProjectEntries {
		sameStudio := existing.StudioName == entry.StudioName
		if existing.StudioID != "" && entry.StudioID != "" {
			sameStudio = existing.StudioID == entry.StudioID
		}
		if !(sameStudio && existing.ID == entry.ID) && len(entries) < maxRecentProjects {
			entries = append(entries, existing)
		}
	}
	settings.RecentProjectEntries = entries
	return recordRecentProjectID(settings, entry.StudioName, entry.ID)
}

func RemoveRecentProject(entry RecentProjectEntry) ([]string, error) {
	if entry.ID == "" || entry.StudioName == "" {
		return nil, fmt.Errorf("project ID and studio name are required")
	}
	return updateUserSettingsValue([]string{keyRecentProjects, keyRecentProjectEntries}, []string{}, func(settings *Settings) ([]string, error) {
		return removeRecentProjectEntry(settings, entry), nil
	})
}

func removeRecentProjectEntry(settings *Settings, entry RecentProjectEntry) []string {
	studioNames := map[string]bool{entry.StudioName: true}
	entries := make([]RecentProjectEntry, 0, len(settings.RecentProjectEntries))
	for _, existing := range settings.RecentProjectEntries {
		sameStudio := existing.StudioName == entry.StudioName
		if existing.StudioID != "" && entry.StudioID != "" {
			sameStudio = existing.StudioID == entry.StudioID
		}
		if sameStudio && existing.ID == entry.ID {
			studioNames[existing.StudioName] = true
			continue
		}
		entries = append(entries, existing)
	}
	settings.RecentProjectEntries = entries
	for studioName := range studioNames {
		ids := settings.RecentProjects[studioName]
		filtered := make([]string, 0, len(ids))
		for _, id := range ids {
			if id != entry.ID && (entry.URI == "" || id != entry.URI) {
				filtered = append(filtered, id)
			}
		}
		if settings.RecentProjects != nil {
			settings.RecentProjects[studioName] = filtered
		}
	}
	return settings.RecentProjects[entry.StudioName]
}

func ClearRecentProject() error {
	return updateUserSettings([]string{keyRecentProjects, keyRecentProjectEntries}, func(settings *Settings) error {
		settings.RecentProjects = make(map[string][]string)
		settings.RecentProjectEntries = nil
		return nil
	})
}

// GetStartupView returns the user's preferred initial view ("dashboard" by default).
func GetStartupView() (string, error) {
	settings, err := loadUserSettings(keyStartupView)
	if err != nil {
		return StartupViewDashboard, err
	}
	if settings.StartupView == StartupViewRecentStudio {
		return StartupViewRecentStudio, nil
	}
	return StartupViewDashboard, nil
}

// SetStartupView persists the preferred initial view ("dashboard" or "recent_studio").
func SetStartupView(view string) error {
	normalized := StartupViewDashboard
	if view == StartupViewRecentStudio {
		normalized = StartupViewRecentStudio
	}
	return updateUserSettings([]string{keyStartupView}, func(settings *Settings) error {
		settings.StartupView = normalized
		return nil
	})
}

// GetRecentFiles returns recently opened files/items capped at limit.
func GetRecentFiles(limit int) ([]RecentFileEntry, error) {
	settings, err := loadUserSettings(keyRecentFiles)
	if err != nil {
		return []RecentFileEntry{}, err
	}
	items := settings.RecentFiles
	if len(items) == 0 {
		return []RecentFileEntry{}, nil
	}
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	result := make([]RecentFileEntry, len(items))
	copy(result, items)
	return result, nil
}

// RecordRecentFile prepends an opened file or item, deduplicating by local path or id.
func RecordRecentFile(entry RecentFileEntry) ([]RecentFileEntry, error) {
	return updateUserSettingsValue([]string{keyRecentFiles}, []RecentFileEntry{}, func(settings *Settings) ([]RecentFileEntry, error) {
		filtered := make([]RecentFileEntry, 0, maxRecentFiles)
		for _, existing := range settings.RecentFiles {
			samePath := entry.LocalPath != "" && existing.LocalPath == entry.LocalPath
			sameID := entry.ID != "" && existing.ID == entry.ID && existing.ProjectID == entry.ProjectID
			if samePath || sameID {
				continue
			}
			filtered = append(filtered, existing)
		}

		updated := append([]RecentFileEntry{entry}, filtered...)
		if len(updated) > maxRecentFiles {
			updated = updated[:maxRecentFiles]
		}
		settings.RecentFiles = updated
		return updated, nil
	})
}

// ClearRecentFiles clears locally recorded recent files.
func ClearRecentFiles() error {
	return updateUserSettings([]string{keyRecentFiles}, func(settings *Settings) error {
		settings.RecentFiles = []RecentFileEntry{}
		return nil
	})
}

// RemoveRecentFile deletes a matching entry from locally tracked recent files.
func RemoveRecentFile(localPath string, id string) ([]RecentFileEntry, error) {
	return updateUserSettingsValue([]string{keyRecentFiles}, []RecentFileEntry{}, func(settings *Settings) ([]RecentFileEntry, error) {
		filtered := make([]RecentFileEntry, 0, len(settings.RecentFiles))
		for _, existing := range settings.RecentFiles {
			matchPath := localPath != "" && existing.LocalPath == localPath
			matchID := id != "" && existing.ID == id
			if matchPath || matchID {
				continue
			}
			filtered = append(filtered, existing)
		}
		settings.RecentFiles = filtered
		return filtered, nil
	})
}

// GetStarredItems returns user-starred assets/collections.
func GetStarredItems() ([]RecentFileEntry, error) {
	settings, err := loadUserSettings(keyStarredItems)
	if err != nil {
		return []RecentFileEntry{}, err
	}
	if len(settings.StarredItems) == 0 {
		return []RecentFileEntry{}, nil
	}
	result := make([]RecentFileEntry, len(settings.StarredItems))
	copy(result, settings.StarredItems)
	return result, nil
}

// AddStarredItem adds or promotes an asset/collection to starred items.
func AddStarredItem(entry RecentFileEntry) ([]RecentFileEntry, error) {
	return updateUserSettingsValue([]string{keyStarredItems}, []RecentFileEntry{}, func(settings *Settings) ([]RecentFileEntry, error) {
		filtered := make([]RecentFileEntry, 0, maxStarredItems)
		for _, existing := range settings.StarredItems {
			sameID := entry.ID != "" && existing.ID == entry.ID && existing.ProjectID == entry.ProjectID
			samePath := entry.LocalPath != "" && existing.LocalPath == entry.LocalPath
			if sameID || samePath {
				continue
			}
			filtered = append(filtered, existing)
		}
		updated := append([]RecentFileEntry{entry}, filtered...)
		if len(updated) > maxStarredItems {
			updated = updated[:maxStarredItems]
		}
		settings.StarredItems = updated
		return updated, nil
	})
}

// RemoveStarredItem removes an asset/collection from starred items.
func RemoveStarredItem(id string, projectId string) ([]RecentFileEntry, error) {
	return updateUserSettingsValue([]string{keyStarredItems}, []RecentFileEntry{}, func(settings *Settings) ([]RecentFileEntry, error) {
		filtered := make([]RecentFileEntry, 0, len(settings.StarredItems))
		for _, existing := range settings.StarredItems {
			sameID := id != "" && existing.ID == id && (projectId == "" || existing.ProjectID == projectId)
			if sameID {
				continue
			}
			filtered = append(filtered, existing)
		}
		settings.StarredItems = filtered
		return filtered, nil
	})
}

func GetAllPinnedProjects() (map[string][]string, error) {
	settings, err := loadUserSettings(keyPinnedProjects)
	if err != nil {
		return map[string][]string{}, err
	}
	if settings.PinnedProjects == nil {
		return map[string][]string{}, nil
	}
	return settings.PinnedProjects, nil
}

func isProjectPinnedInSettings(settings Settings, studioName string, projectID string) bool {
	if projectID == "" || settings.PinnedProjects == nil {
		return false
	}
	for _, id := range settings.PinnedProjects[studioName] {
		if id == projectID {
			return true
		}
	}
	return false
}

func GetPinnedProjectEntries() ([]PinnedProjectEntry, error) {
	settings, err := loadUserSettings(keyPinnedProjectEntries, keyPinnedProjects)
	if err != nil {
		return []PinnedProjectEntry{}, err
	}
	entries := make([]PinnedProjectEntry, 0, len(settings.PinnedProjectEntries))
	for _, entry := range settings.PinnedProjectEntries {
		if isProjectPinnedInSettings(settings, entry.StudioName, entry.ID) {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

func UpsertPinnedProjectEntry(entry PinnedProjectEntry) ([]PinnedProjectEntry, error) {
	if entry.ID == "" {
		return GetPinnedProjectEntries()
	}
	return updateUserSettingsValue([]string{keyPinnedProjectEntries, keyPinnedProjects}, []PinnedProjectEntry{}, func(settings *Settings) ([]PinnedProjectEntry, error) {
		updated := make([]PinnedProjectEntry, 0, len(settings.PinnedProjectEntries)+1)
		replaced := false
		for _, existing := range settings.PinnedProjectEntries {
			if !isProjectPinnedInSettings(*settings, existing.StudioName, existing.ID) {
				continue
			}
			if existing.ID == entry.ID && existing.StudioName == entry.StudioName {
				updated = append(updated, entry)
				replaced = true
				continue
			}
			updated = append(updated, existing)
		}
		if !replaced && isProjectPinnedInSettings(*settings, entry.StudioName, entry.ID) {
			updated = append(updated, entry)
		}
		settings.PinnedProjectEntries = updated
		return updated, nil
	})
}

func UnpinProject(studioName string, projectId string) ([]string, error) {
	return updateUserSettingsValue([]string{keyPinnedProjectEntries, keyPinnedProjects}, []string{}, func(settings *Settings) ([]string, error) {
		if settings.PinnedProjects == nil {
			return []string{}, nil
		}
		projects := settings.PinnedProjects[studioName]
		for i, project := range projects {
			if project == projectId {
				projects = append(projects[:i], projects[i+1:]...)
				break
			}
		}
		settings.PinnedProjects[studioName] = projects
		if len(settings.PinnedProjectEntries) > 0 {
			filtered := make([]PinnedProjectEntry, 0, len(settings.PinnedProjectEntries))
			for _, entry := range settings.PinnedProjectEntries {
				if entry.ID == projectId && entry.StudioName == studioName {
					continue
				}
				filtered = append(filtered, entry)
			}
			settings.PinnedProjectEntries = filtered
		}
		return settings.PinnedProjects[studioName], nil
	})
}

func AddStudio(studio Studio) error {
	return updateUserSettings([]string{keyStudios}, func(settings *Settings) error {
		settings.Studios = append(settings.Studios, studio)
		return nil
	})
}

func GetCachedStudios() ([]Studio, error) {
	settings, err := loadUserSettings(keyStudios)
	return settings.Studios, err
}

func DiscoverStudios(account auth_service.AccountToken) ([]Studio, error) {
	projectsPath, err := GetProjectDirectory()
	if err != nil {
		return nil, err
	}
	personal := Studio{Name: "Personal", Url: projectsPath}
	if account.IsOffline() {
		return []Studio{personal}, nil
	}
	if account.IsStudioAuth() {
		studio := Studio{Id: account.StudioId, Name: "Private Studio", Url: account.AuthHost, Active: true, HostingMode: "private"}
		info, err := studio_service.GetStudioInfo(account.AuthHost)
		if err != nil {
			return []Studio{studio}, err
		}
		studio.Id = info.Id
		if info.Name != "" {
			studio.Name = info.Name
		}
		studio.Url = info.Url
		studio.AltUrl = info.AltUrl
		studio.HasLogo = info.HasLogo
		studio.LogoMTime = info.LogoMTime
		studio.ProjectSchema = info.ProjectSchema
		studio.API = info.API
		studio.Capabilities = info.Capabilities
		return []Studio{studio}, nil
	}

	studios := []Studio{personal}
	discovered, err := studio_service.GetUserStudios()
	if err != nil {
		return studios, err
	}
	for _, studio := range discovered {
		studios = append(studios, Studio{
			Id: studio.Id, Name: studio.Name, Url: studio.URL, AltUrl: studio.AltURL,
			Active: flexBool(studio.Active), HostingMode: studio.HostingMode,
			HasLogo: studio.HasLogo, LogoMTime: studio.LogoMTime, API: studio.API,
		})
	}
	if sharedOwners, sharedErr := studio_service.GetSharedPersonalStudios(); sharedErr != nil {
		log.Printf("Failed to discover shared personal studios: %v", sharedErr)
	} else {
		for _, owner := range sharedOwners {
			studios = append(studios, Studio{
				Id:          "shared-user:" + owner.OwnerId,
				Name:        owner.OwnerName,
				Url:         projectsPath,
				Active:      true,
				HostingMode: "shared_personal",
				OwnerId:     owner.OwnerId,
			})
		}
	}
	return studios, nil
}

func GetProjectWorkspaces(projectId string) ([]interface{}, error) {
	settings, err := loadUserSettings(keyWorkSpaces)
	if err != nil {
		return []interface{}{}, err
	}

	user, err := auth_service.GetActiveUser()
	if err != nil {
		return []interface{}{}, err
	}

	projectWorkspace := map[string]interface{}{
		"name":                 "Project",
		"filters":              map[string]interface{}{"assetFilters": []interface{}{}, "collectionFilters": []interface{}{}, "resourceFilters": []interface{}{}},
		"workspaceSearchQuery": "",
		"collection":           nil,
	}

	assetFilter := map[string]interface{}{
		"email":      user.Email,
		"first_name": user.FirstName,
		"id":         user.Id,
		"last_name":  user.LastName,
		"type":       "assignation",
		"username":   user.Username,
	}
	myTasksWorkspace := map[string]interface{}{
		"name":                 "My Tasks",
		"filters":              map[string]interface{}{"assetFilters": []interface{}{assetFilter}, "collectionFilters": []interface{}{}, "resourceFilters": []interface{}{}, "showAssets": true, "onlyAssets": true},
		"workspaceSearchQuery": "",
		"collection":           nil,
	}

	projectWorkspaces, exists := settings.WorkSpaces[projectId]
	if !exists {
		projectWorkspaces = append(projectWorkspaces, projectWorkspace)
		projectWorkspaces = append(projectWorkspaces, myTasksWorkspace)
		return projectWorkspaces, nil
	}
	projectWorkspaces = append([]interface{}{projectWorkspace, myTasksWorkspace}, projectWorkspaces...)
	return projectWorkspaces, nil
}

// GetCodeEditorSession returns the saved editor session for a project.
func GetCodeEditorSession(projectId string) (CodeEditorSession, error) {
	settings, err := loadUserSettings(keyCodeEditorSessions)
	if err != nil {
		return CodeEditorSession{}, err
	}
	if settings.CodeEditorSessions == nil {
		return CodeEditorSession{}, nil
	}
	return settings.CodeEditorSessions[projectId], nil
}

// SetCodeEditorSession saves the editor session for a project.
func SetCodeEditorSession(projectId string, session CodeEditorSession) error {
	return updateUserSettings([]string{keyCodeEditorSessions}, func(settings *Settings) error {
		if settings.CodeEditorSessions == nil {
			settings.CodeEditorSessions = make(map[string]CodeEditorSession)
		}
		settings.CodeEditorSessions[projectId] = session
		return nil
	})
}

func AddProjectWorkspace(projectId string, workspaceData interface{}) error {
	return updateUserSettings([]string{keyWorkSpaces}, func(settings *Settings) error {
		// check if settings.WorkSpaces is nil
		if settings.WorkSpaces == nil {
			settings.WorkSpaces = make(map[string][]interface{})
		}

		if _, exists := settings.WorkSpaces[projectId]; !exists {
			settings.WorkSpaces[projectId] = []interface{}{}
		}

		projectWorkspaces := settings.WorkSpaces[projectId]
		projectWorkspaces = append(projectWorkspaces, workspaceData)
		settings.WorkSpaces[projectId] = projectWorkspaces
		return nil
	})
}

func RemoveProjectWorkspace(projectId string, workspaceName string) error {
	return updateUserSettings([]string{keyWorkSpaces}, func(settings *Settings) error {
		projectWorkspaces := settings.WorkSpaces[projectId]
		for i, workspace := range projectWorkspaces {
			if workspaceName == workspace.(map[string]interface{})["name"] {
				projectWorkspaces = append(projectWorkspaces[:i], projectWorkspaces[i+1:]...)
				break
			}
		}
		settings.WorkSpaces[projectId] = projectWorkspaces
		return nil
	})
}

// UpdateProjectWorkspace replaces an existing workspace configuration by name.
func UpdateProjectWorkspace(projectId string, workspaceName string, workspaceData interface{}) error {
	return updateUserSettings([]string{keyWorkSpaces}, func(settings *Settings) error {
		if settings.WorkSpaces == nil {
			return fmt.Errorf("no workspaces found for project %s", projectId)
		}

		projectWorkspaces, exists := settings.WorkSpaces[projectId]
		if !exists {
			return fmt.Errorf("no workspaces found for project %s", projectId)
		}

		for i, workspace := range projectWorkspaces {
			if workspaceName == workspace.(map[string]interface{})["name"] {
				projectWorkspaces[i] = workspaceData
				settings.WorkSpaces[projectId] = projectWorkspaces
				return nil
			}
		}

		return fmt.Errorf("workspace %s not found in project %s", workspaceName, projectId)
	})
}

// ========== Integration Credentials Management ==========

// integrationKeyringService is the OS-keyring service name under which
// integration access/refresh tokens are stored. Storing them in the keyring
// (Windows Credential Manager / macOS Keychain / libsecret) keeps API keys
// off disk in plaintext.
const integrationKeyringService = "clustta-integration"

type integrationKeyringPayload struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

func integrationSecretKey(accountID, integrationID string) string {
	return accountID + "/" + integrationID
}

func loadIntegrationSecrets(key string) (string, string, error) {
	raw, err := keyring.Get(integrationKeyringService, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	var payload integrationKeyringPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return "", "", err
	}
	return payload.AccessToken, payload.RefreshToken, nil
}

func storeIntegrationSecrets(key, accessToken, refreshToken string) error {
	if accessToken == "" && refreshToken == "" {
		err := keyring.Delete(integrationKeyringService, key)
		if errors.Is(err, keyring.ErrNotFound) {
			return nil
		}
		return err
	}
	payload, err := json.Marshal(integrationKeyringPayload{
		AccessToken: accessToken, RefreshToken: refreshToken,
	})
	if err != nil {
		return err
	}
	return keyring.Set(integrationKeyringService, key, string(payload))
}

func migrateIntegrationCredentials(accountID string, credentials map[string]IntegrationCredential) error {
	for id, cred := range credentials {
		key := integrationSecretKey(accountID, id)
		access, refresh, err := loadIntegrationSecrets(key)
		if err != nil {
			return err
		}
		if access == "" && refresh == "" {
			// Older clients used unscoped keyring entries; import only credentials belonging to this account.
			access, refresh, err = loadIntegrationSecrets(id)
			if err != nil {
				return err
			}
			if access == "" {
				access = cred.AccessToken
			}
			if refresh == "" {
				refresh = cred.RefreshToken
			}
			if access != "" || refresh != "" {
				if err = storeIntegrationSecrets(key, access, refresh); err != nil {
					return err
				}
				savedAccess, savedRefresh, err := loadIntegrationSecrets(key)
				if err != nil {
					return err
				}
				if savedAccess != access || savedRefresh != refresh {
					return fmt.Errorf("integration keyring migration verification failed")
				}
			}
		}
		cred.AccessToken = ""
		cred.RefreshToken = ""
		credentials[id] = cred
	}
	return nil
}

// GetIntegrationCredential joins account metadata with secrets from the OS keyring.
func GetIntegrationCredential(integrationId string) (IntegrationCredential, error) {
	var cred IntegrationCredential
	err := withUserSettingsDB(func(db *sqlx.DB, accountID string) error {
		settings, err := readSettings(db, []string{keyIntegrationCreds})
		if err != nil {
			return err
		}
		stored, exists := settings.IntegrationCreds[integrationId]
		access, refresh, err := loadIntegrationSecrets(integrationSecretKey(accountID, integrationId))
		if err != nil {
			return err
		}
		if !exists && access == "" && refresh == "" {
			return fmt.Errorf("no credentials found for %s", integrationId)
		}
		cred = stored
		cred.IntegrationId = integrationId
		cred.AccessToken = access
		cred.RefreshToken = refresh
		return nil
	})
	return cred, err
}

// SaveIntegrationCredential stores secrets in the OS keyring and metadata in SQLite.
func SaveIntegrationCredential(cred IntegrationCredential) error {
	return withUserSettingsDB(func(db *sqlx.DB, accountID string) error {
		return updateSettings(db, []string{keyIntegrationCreds}, func(settings *Settings) error {
			if err := storeIntegrationSecrets(integrationSecretKey(accountID, cred.IntegrationId), cred.AccessToken, cred.RefreshToken); err != nil {
				return fmt.Errorf("failed to store integration secrets in keyring: %w", err)
			}
			if settings.IntegrationCreds == nil {
				settings.IntegrationCreds = make(map[string]IntegrationCredential)
			}
			cred.AccessToken = ""
			cred.RefreshToken = ""
			settings.IntegrationCreds[cred.IntegrationId] = cred
			return nil
		})
	})
}

// DeleteIntegrationCredential removes account credentials and keyring secrets.
func DeleteIntegrationCredential(integrationId string) error {
	return withUserSettingsDB(func(db *sqlx.DB, accountID string) error {
		return updateSettings(db, []string{keyIntegrationCreds}, func(settings *Settings) error {
			if err := storeIntegrationSecrets(integrationSecretKey(accountID, integrationId), "", ""); err != nil {
				return err
			}
			delete(settings.IntegrationCreds, integrationId)
			return nil
		})
	})
}

// ========== Dependency Preset Management ==========

// GetProjectDependencyPresets retrieves all dependency presets for a project.
func GetProjectDependencyPresets(projectId string) ([]interface{}, error) {
	settings, err := loadUserSettings(keyDependencyPresets)
	if err != nil {
		return []interface{}{}, err
	}

	presets, exists := settings.DependencyPresets[projectId]
	if !exists {
		return []interface{}{}, nil
	}
	return presets, nil
}

// AddDependencyPreset adds a dependency preset to a project.
// If a preset with the same name exists, it will be overwritten.
func AddDependencyPreset(projectId string, presetData interface{}) error {
	return updateUserSettings([]string{keyDependencyPresets}, func(settings *Settings) error {
		if settings.DependencyPresets == nil {
			settings.DependencyPresets = make(map[string][]interface{})
		}

		if _, exists := settings.DependencyPresets[projectId]; !exists {
			settings.DependencyPresets[projectId] = []interface{}{}
		}

		projectPresets := settings.DependencyPresets[projectId]
		presetName := presetData.(map[string]interface{})["name"]

		// Remove existing preset with the same name if it exists
		for i, preset := range projectPresets {
			if presetName == preset.(map[string]interface{})["name"] {
				projectPresets = append(projectPresets[:i], projectPresets[i+1:]...)
				break
			}
		}

		projectPresets = append(projectPresets, presetData)
		settings.DependencyPresets[projectId] = projectPresets
		return nil
	})
}

// RemoveDependencyPreset removes a dependency preset from a project.
func RemoveDependencyPreset(projectId string, presetName string) error {
	return updateUserSettings([]string{keyDependencyPresets}, func(settings *Settings) error {
		projectPresets := settings.DependencyPresets[projectId]
		for i, preset := range projectPresets {
			if presetName == preset.(map[string]interface{})["name"] {
				projectPresets = append(projectPresets[:i], projectPresets[i+1:]...)
				break
			}
		}
		settings.DependencyPresets[projectId] = projectPresets
		return nil
	})
}

// UpdateDependencyPreset updates an existing dependency preset.
func UpdateDependencyPreset(projectId string, presetName string, updatedPreset interface{}) error {
	return updateUserSettings([]string{keyDependencyPresets}, func(settings *Settings) error {
		projectPresets := settings.DependencyPresets[projectId]
		for i, preset := range projectPresets {
			if presetName == preset.(map[string]interface{})["name"] {
				projectPresets[i] = updatedPreset
				break
			}
		}
		settings.DependencyPresets[projectId] = projectPresets
		return nil
	})
}

// ========== Ignore List Preset Management ==========

// GetIgnoreListPresets retrieves all user-defined ignore list presets.
// Returns a map of preset name to its list of ignore patterns.
func GetIgnoreListPresets() (map[string][]string, error) {
	settings, err := loadUserSettings(keyIgnoreListPresets)
	if err != nil {
		return map[string][]string{}, err
	}
	if settings.IgnoreListPresets == nil {
		return map[string][]string{}, nil
	}
	return settings.IgnoreListPresets, nil
}

// AddIgnoreListPreset stores an ignore list preset under the given name.
// If a preset with the same name already exists, it is overwritten.
func AddIgnoreListPreset(name string, entries []string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("preset name cannot be empty")
	}
	return updateUserSettings([]string{keyIgnoreListPresets}, func(settings *Settings) error {
		if settings.IgnoreListPresets == nil {
			settings.IgnoreListPresets = make(map[string][]string)
		}
		if entries == nil {
			entries = []string{}
		}
		settings.IgnoreListPresets[name] = entries
		return nil
	})
}

// RemoveIgnoreListPreset deletes an ignore list preset by name.
func RemoveIgnoreListPreset(name string) error {
	return updateUserSettings([]string{keyIgnoreListPresets}, func(settings *Settings) error {
		if settings.IgnoreListPresets == nil {
			return nil
		}
		delete(settings.IgnoreListPresets, name)
		return nil
	})
}

// IsPathAllowed checks whether the given path falls within a registered project directory.
// Allowed roots: ProjectsDir, SharedProjectsDir, all ProjectLocation paths, and OS temp dir.
func IsPathAllowed(path string) bool {
	cleaned := filepath.Clean(path)
	absPath, err := filepath.Abs(cleaned)
	if err != nil {
		return false
	}

	var roots []string

	s, err := loadUserSettings(keyProjectLocations, keyProjectsDir, keySharedProjectsDir)
	if err != nil {
		return false
	}

	if s.ProjectsDir != "" {
		roots = append(roots, s.ProjectsDir)
	}
	if s.SharedProjectsDir != "" {
		roots = append(roots, s.SharedProjectsDir)
	}
	for _, loc := range s.ProjectLocations {
		if loc.Path != "" {
			roots = append(roots, loc.Path)
		}
	}
	roots = append(roots, os.TempDir())

	for _, root := range roots {
		cleanRoot := filepath.Clean(root)
		absRoot, err := filepath.Abs(cleanRoot)
		if err != nil {
			continue
		}
		if strings.EqualFold(absPath, absRoot) || strings.HasPrefix(strings.ToLower(absPath), strings.ToLower(absRoot)+string(os.PathSeparator)) {
			return true
		}
	}

	activeProjectWorkingDirMu.RLock()
	activeDir := activeProjectWorkingDir
	activeProjectWorkingDirMu.RUnlock()
	if activeDir != "" {
		lowerAbs := strings.ToLower(absPath)
		if lowerAbs == activeDir || strings.HasPrefix(lowerAbs, activeDir+string(os.PathSeparator)) {
			return true
		}
	}

	return false
}

// ========== Project Location Management ==========

// GetAllLocationPaths returns all configured project locations
func GetAllLocationPaths() ([]ProjectLocation, error) {
	settings, err := loadUserSettings(keyProjectLocations)
	if err != nil {
		return []ProjectLocation{}, err
	}

	// Resolve bookmarks on macOS
	if runtime.GOOS == "darwin" {
		for i := range settings.ProjectLocations {
			if len(settings.ProjectLocations[i].Bookmark) > 0 && !IsBookmarkStale(settings.ProjectLocations[i].Bookmark) {
				resolvedPath, err := ResolveBookmark(settings.ProjectLocations[i].Bookmark)
				if err == nil {
					if _, err := os.Stat(resolvedPath); err == nil {
						settings.ProjectLocations[i].Path = resolvedPath
					}
				}
			}
		}
	}

	return settings.ProjectLocations, nil
}

// GetDefaultLocation returns the default project location
func GetDefaultLocation() (ProjectLocation, error) {
	settings, err := loadUserSettings(keyProjectLocations)
	if err != nil {
		return ProjectLocation{}, err
	}

	// Find default location
	for _, loc := range settings.ProjectLocations {
		if loc.IsDefault {
			// Resolve bookmark on macOS
			if runtime.GOOS == "darwin" {
				if len(loc.Bookmark) > 0 && !IsBookmarkStale(loc.Bookmark) {
					resolvedPath, err := ResolveBookmark(loc.Bookmark)
					if err == nil {
						if _, err := os.Stat(resolvedPath); err == nil {
							loc.Path = resolvedPath
						}
					}
				}
			}
			return loc, nil
		}
	}

	// If no default found but locations exist, return first one
	if len(settings.ProjectLocations) > 0 {
		return settings.ProjectLocations[0], nil
	}

	return ProjectLocation{}, fmt.Errorf("no project locations configured")
}

// AddProjectLocation adds a new project location
func AddProjectLocation(name, path string) (ProjectLocation, error) {
	return updateUserSettingsValue([]string{keyDefaultLocationID, keyProjectLocations}, ProjectLocation{}, func(settings *Settings) (ProjectLocation, error) {
		return addProjectLocation(settings, name, path)
	})
}

func addProjectLocation(settings *Settings, name, path string) (ProjectLocation, error) {
	// Initialize if needed
	if settings.ProjectLocations == nil {
		settings.ProjectLocations = []ProjectLocation{}
	}

	// Check for duplicate paths
	for _, loc := range settings.ProjectLocations {
		if loc.Path == path {
			return ProjectLocation{}, fmt.Errorf("location with path %s already exists", path)
		}
	}

	// Create new location
	newLocation := ProjectLocation{
		ID:         uuid.NewString(),
		Name:       name,
		Path:       path,
		IsDefault:  len(settings.ProjectLocations) == 0, // First location is default
		ProjectIDs: []string{},
	}

	bookmarkData, err := prepareDirectoryBookmark(path)
	if err != nil {
		return ProjectLocation{}, err
	}
	newLocation.Bookmark = bookmarkData

	settings.ProjectLocations = append(settings.ProjectLocations, newLocation)

	// Set as default if it's the first location
	if newLocation.IsDefault {
		settings.DefaultLocationID = newLocation.ID
	}

	return newLocation, nil
}

// RemoveProjectLocation removes a project location by ID
func RemoveProjectLocation(locationID string) error {
	return updateUserSettings([]string{keyDefaultLocationID, keyProjectLocations}, func(settings *Settings) error {
		// Can't remove if only one location
		if len(settings.ProjectLocations) <= 1 {
			return fmt.Errorf("cannot remove the last project location")
		}

		// Check if location has projects assigned
		for i, loc := range settings.ProjectLocations {
			if loc.ID == locationID {
				if len(loc.ProjectIDs) > 0 {
					return fmt.Errorf("cannot remove location: %d project(s) are using it", len(loc.ProjectIDs))
				}

				// Remove location
				settings.ProjectLocations = append(settings.ProjectLocations[:i], settings.ProjectLocations[i+1:]...)

				// If removing default, set first remaining location as default
				if loc.IsDefault && len(settings.ProjectLocations) > 0 {
					settings.ProjectLocations[0].IsDefault = true
					settings.DefaultLocationID = settings.ProjectLocations[0].ID
				}

				return nil
			}
		}

		return fmt.Errorf("location with ID %s not found", locationID)
	})
}

// UpdateProjectLocation updates an existing project location
func UpdateProjectLocation(locationID, name, path string) error {
	return updateUserSettings([]string{keyProjectLocations}, func(settings *Settings) error {
		return updateProjectLocation(settings, locationID, name, path)
	})
}

func updateProjectLocation(settings *Settings, locationID, name, path string) error {
	for i, loc := range settings.ProjectLocations {
		if loc.ID == locationID {
			// Update name
			if name != "" {
				settings.ProjectLocations[i].Name = name
			}

			// Update path and bookmark
			if path != "" {
				// Check for duplicate paths (excluding current location) only when the path changes
				if path != loc.Path {
					for j, otherLoc := range settings.ProjectLocations {
						if j != i && otherLoc.Path == path {
							return fmt.Errorf("location with path %s already exists", path)
						}
					}

					settings.ProjectLocations[i].Path = path
				}

				bookmarkData, err := prepareDirectoryBookmark(path)
				if err != nil {
					return err
				}
				settings.ProjectLocations[i].Bookmark = bookmarkData
			}

			return nil
		}
	}

	return fmt.Errorf("location with ID %s not found", locationID)
}

// SetDefaultLocation sets a location as the default
func SetDefaultLocation(locationID string) error {
	return updateUserSettings([]string{keyDefaultLocationID, keyProjectLocations}, func(settings *Settings) error {
		found := false
		for i := range settings.ProjectLocations {
			if settings.ProjectLocations[i].ID == locationID {
				settings.ProjectLocations[i].IsDefault = true
				settings.DefaultLocationID = locationID
				found = true
			} else {
				settings.ProjectLocations[i].IsDefault = false
			}
		}

		if !found {
			return fmt.Errorf("location with ID %s not found", locationID)
		}

		return nil
	})
}

// AssignProjectToLocation assigns a project to a specific location
func AssignProjectToLocation(projectID, locationID string) error {
	return updateUserSettings([]string{keyProjectLocations}, func(settings *Settings) error {
		// Remove project from all locations first
		for i := range settings.ProjectLocations {
			for j, pid := range settings.ProjectLocations[i].ProjectIDs {
				if pid == projectID {
					settings.ProjectLocations[i].ProjectIDs = append(
						settings.ProjectLocations[i].ProjectIDs[:j],
						settings.ProjectLocations[i].ProjectIDs[j+1:]...,
					)
					break
				}
			}
		}

		// Add project to specified location
		for i := range settings.ProjectLocations {
			if settings.ProjectLocations[i].ID == locationID {
				// Check if already assigned
				for _, pid := range settings.ProjectLocations[i].ProjectIDs {
					if pid == projectID {
						return nil // Already assigned
					}
				}
				settings.ProjectLocations[i].ProjectIDs = append(settings.ProjectLocations[i].ProjectIDs, projectID)
				return nil
			}
		}

		return fmt.Errorf("location with ID %s not found", locationID)
	})
}

// GetProjectLocation returns the location ID for a project
func GetProjectLocation(projectID string) (string, error) {
	settings, err := loadUserSettings(keyProjectLocations)
	if err != nil {
		return "", err
	}

	for _, loc := range settings.ProjectLocations {
		for _, pid := range loc.ProjectIDs {
			if pid == projectID {
				return loc.ID, nil
			}
		}
	}

	return "", fmt.Errorf("project not assigned to any location")
}

// GetLocationUsage returns the count of projects using a location
func GetLocationUsage(locationID string) (int, error) {
	settings, err := loadUserSettings(keyProjectLocations)
	if err != nil {
		return 0, err
	}

	for _, loc := range settings.ProjectLocations {
		if loc.ID == locationID {
			return len(loc.ProjectIDs), nil
		}
	}

	return 0, fmt.Errorf("location with ID %s not found", locationID)
}

// CanDeleteLocation returns true if location can be safely deleted
func CanDeleteLocation(locationID string) (bool, error) {
	settings, err := loadUserSettings(keyProjectLocations)
	if err != nil {
		return false, err
	}

	// Can't remove if only one location
	if len(settings.ProjectLocations) <= 1 {
		return false, nil
	}

	for _, loc := range settings.ProjectLocations {
		if loc.ID == locationID {
			return len(loc.ProjectIDs) == 0, nil
		}
	}

	return false, fmt.Errorf("location with ID %s not found", locationID)
}

// LocationHealth represents the health status of a location
type LocationHealth struct {
	ID        string `json:"id"`
	Exists    bool   `json:"exists"`
	Writable  bool   `json:"writable"`
	FreeSpace int64  `json:"free_space"`
	Stale     bool   `json:"stale"` // darwin: security-scoped bookmark needs re-selection
}

// CheckLocationHealth checks the health of a specific location
func CheckLocationHealth(locationID string) (LocationHealth, error) {
	settings, err := loadUserSettings(keyProjectLocations)
	if err != nil {
		return LocationHealth{}, err
	}

	for _, loc := range settings.ProjectLocations {
		if loc.ID == locationID {
			health := LocationHealth{
				ID:        locationID,
				Exists:    false,
				Writable:  false,
				FreeSpace: 0,
			}

			// On macOS, a security-scoped bookmark can go stale even when the
			// path still exists, leaving the sandbox without access to the folder.
			if runtime.GOOS == "darwin" && len(loc.Bookmark) > 0 {
				health.Stale = IsBookmarkStale(loc.Bookmark)
			}

			// Check if path exists
			if _, err := os.Stat(loc.Path); err == nil {
				health.Exists = true

				// Check if writable
				testFile := filepath.Join(loc.Path, ".clustta_write_test")
				if err := os.WriteFile(testFile, []byte("test"), 0644); err == nil {
					health.Writable = true
					os.Remove(testFile)
				}

				// TODO: Get free space if needed
			}

			return health, nil
		}
	}

	return LocationHealth{}, fmt.Errorf("location with ID %s not found", locationID)
}

// CheckAllLocationsHealth checks the health of all locations
func CheckAllLocationsHealth() ([]LocationHealth, error) {
	settings, err := loadUserSettings(keyProjectLocations)
	if err != nil {
		return []LocationHealth{}, err
	}

	healthStatuses := []LocationHealth{}
	for _, loc := range settings.ProjectLocations {
		health, err := CheckLocationHealth(loc.ID)
		if err != nil {
			log.Printf("Error checking health for location %s: %v", loc.Name, err)
			continue
		}
		healthStatuses = append(healthStatuses, health)
	}

	return healthStatuses, nil
}

// SystemBookmarksHealth reports staleness of the top-level projects directory bookmarks.
type SystemBookmarksHealth struct {
	ProjectsDirStale       bool `json:"projects_dir_stale"`
	SharedProjectsDirStale bool `json:"shared_projects_dir_stale"`
}

// CheckSystemBookmarksHealth reports whether the projects or shared projects
// directory security-scoped bookmarks have gone stale on macOS.
func CheckSystemBookmarksHealth() (SystemBookmarksHealth, error) {
	health := SystemBookmarksHealth{}
	if runtime.GOOS != "darwin" {
		return health, nil
	}

	settings, err := loadUserSettings(keyProjectsDirBookmark, keySharedProjectsDirBookmark)
	if err != nil {
		return health, err
	}

	if len(settings.ProjectsDirBookmark) > 0 {
		health.ProjectsDirStale = IsBookmarkStale(settings.ProjectsDirBookmark)
	}
	if len(settings.SharedProjectsDirBookmark) > 0 {
		health.SharedProjectsDirStale = IsBookmarkStale(settings.SharedProjectsDirBookmark)
	}

	return health, nil
}
