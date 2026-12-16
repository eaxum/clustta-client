package settings

import (
	"clustta/internal/auth_service"
	"clustta/internal/compatibility"
	"clustta/internal/server/models"
	"clustta/internal/studio_service"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/google/uuid"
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
	maxFavoriteItems        = 50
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
	Studios            []Studio                         `json:"studios"`
	WorkSpaces         map[string][]interface{}         `json:"workspaces"`
	CodeEditorSessions map[string]CodeEditorSession     `json:"code_editor_sessions,omitempty"`
	DependencyPresets  map[string][]interface{}         `json:"dependency_presets"`
	IgnoreListPresets  map[string][]string              `json:"ignore_list_presets"`
	IntegrationCreds   map[string]IntegrationCredential `json:"integration_credentials"`
	LastStudio         string                           `json:"last_studio"`
	CurrentVersion     string                           `json:"current_version"`
	StartupView        string                           `json:"startup_view,omitempty"`
	RecentFiles        []RecentFileEntry                `json:"recent_files,omitempty"`
	FavoriteItems      []RecentFileEntry                `json:"favorite_items,omitempty"`
}

func loadUserSettings() (Settings, error) {
	settings := Settings{}
	settingsFile, err := GetUserSettingsPath()
	if err != nil {
		return settings, err
	}

	err = os.MkdirAll(filepath.Dir(settingsFile), os.ModePerm)
	if err != nil {
		return settings, err
	}

	_, err = os.Stat(settingsFile)
	if os.IsNotExist(err) {
		err = saveSettings(Settings{})
		if err != nil {
			return settings, err
		}
	}

	file, err := os.ReadFile(settingsFile)
	if err != nil {
		return settings, err
	}
	err = json.Unmarshal(file, &settings)
	if err != nil {
		return settings, err
	}

	legacySettings := struct {
		UseGrid *bool `json:"use_grid"`
	}{}
	if err = json.Unmarshal(file, &legacySettings); err != nil {
		return settings, err
	}

	settingsChanged := migrateViewModes(&settings, legacySettings.UseGrid)
	settingsChanged = migrateLocationIDsToUUID(&settings) || settingsChanged
	if settingsChanged {
		if saveErr := saveSettings(settings); saveErr != nil {
			log.Printf("Failed to persist settings migration: %v", saveErr)
		}
	}

	return settings, nil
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

func saveSettings(settings Settings) error {
	settingsFile, err := GetUserSettingsPath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(settingsFile, data, 0644)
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
	settings, err := loadUserSettings()
	if err != nil {
		return false, err
	}
	return settings.EulaAccepted, nil
}

func SetEulaAccepted(eulaAccepted bool) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.EulaAccepted = eulaAccepted
	return saveSettings(settings)
}

func GetCurrentVersion() (string, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return "", err
	}
	return settings.CurrentVersion, nil
}

func SetCurrentVersion(versionNumber string) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.CurrentVersion = versionNumber
	return saveSettings(settings)
}

func GetLastStudio() (string, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return "", err
	}
	return settings.LastStudio, nil
}

func SetLastStudio(name string) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.LastStudio = name
	return saveSettings(settings)
}

func ClearLastStudio() error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.LastStudio = ""
	return saveSettings(settings)
}

func GetIconScheme() (string, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return "", err
	}
	if settings.IconScheme == "" {
		settings.IconScheme = "solid"
	}
	return settings.IconScheme, nil
}

func SetIconScheme(iconScheme string) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.IconScheme = iconScheme
	return saveSettings(settings)
}

func GetTheme() (string, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return "", err
	}
	if settings.Theme == "" {
		settings.Theme = "dark"
	}
	return settings.Theme, nil
}

func SetTheme(theme string) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.Theme = theme
	return saveSettings(settings)
}

// GetThemeTint returns the current theme tint name, defaulting to "neutral".
func GetThemeTint() (string, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.ThemeTint = tint
	return saveSettings(settings)
}

// GetInterfaceFont returns the selected interface font.
func GetInterfaceFont() (string, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.InterfaceFont = font
	return saveSettings(settings)
}

func isValidInterfaceFont(font string) bool {
	return font == interfaceFontSora ||
		font == interfaceFontInter ||
		font == interfaceFontJetBrainsMono ||
		font == interfaceFontSourGummy
}

// GetInterfaceTextSize returns the interface text size in pixels.
func GetInterfaceTextSize() (int, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.InterfaceTextSize = size
	return saveSettings(settings)
}

func isValidInterfaceTextSize(size int) bool {
	return size >= minimumInterfaceTextSize && size <= maximumInterfaceTextSize
}

// GetLanguage returns the user's language preference or defaults to "en".
func GetLanguage() (string, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.Language = language
	return saveSettings(settings)
}

// GetDefaultViewMode retrieves the default view mode setting.
// Returns "list", "grid", "kanban", or "columns".
func GetDefaultViewMode() (string, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.DefaultViewMode = viewMode
	return saveSettings(settings)
}

// GetUntrackedVisibility returns whether untracked items are visible in the browser.
// Defaults to true if not set.
func GetUntrackedVisibility() (bool, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.UntrackedVisibility = &enabled
	return saveSettings(settings)
}

// GetSyncAfterCheckpoint returns whether auto-sync after checkpoint is enabled.
// Defaults to false if not set.
func GetSyncAfterCheckpoint() (bool, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return false, err
	}
	return settings.SyncAfterCheckpoint, nil
}

// SetSyncAfterCheckpoint sets the auto-sync after checkpoint preference.
func SetSyncAfterCheckpoint(enabled bool) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.SyncAfterCheckpoint = enabled
	return saveSettings(settings)
}

// GetUseUpdateSync returns whether the experimental non-destructive update
// sync is enabled. Defaults to false.
func GetUseUpdateSync() (bool, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return false, err
	}
	return settings.UseUpdateSync, nil
}

// SetUseUpdateSync sets whether the experimental non-destructive update sync
// is enabled in place of the destructive pull during polling.
func SetUseUpdateSync(enabled bool) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.UseUpdateSync = enabled
	return saveSettings(settings)
}

// GetMetadataOnlyStorage returns whether downloaded and uploaded chunks are discarded.
// Defaults to false.
func GetMetadataOnlyStorage() (bool, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return false, err
	}
	return settings.MetadataOnlyStorage, nil
}

// SetMetadataOnlyStorage sets whether downloaded and uploaded chunks are discarded.
func SetMetadataOnlyStorage(enabled bool) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.MetadataOnlyStorage = enabled
	return saveSettings(settings)
}

// GetOverwriteDroppedFiles returns whether OS file drops overwrite matching files.
// Defaults to true to preserve the current experimental drop behavior.
func GetOverwriteDroppedFiles() (bool, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.OverwriteDroppedFiles = &enabled
	return saveSettings(settings)
}

// GetMinimizeOnClose returns whether the app should minimize to tray on close.
// Defaults to true if not explicitly set.
func GetMinimizeOnClose() (bool, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.MinimizeOnClose = &enabled
	return saveSettings(settings)
}

// GetMotionPreference returns the user's interface motion preference.
func GetMotionPreference() (string, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.MotionPreference = preference
	return saveSettings(settings)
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
	settings, err := loadUserSettings()
	if err != nil {
		return false, err
	}
	return settings.BridgeEnabled, nil
}

// SetBridgeEnabled sets the bridge HTTP server enabled preference.
func SetBridgeEnabled(enabled bool) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.BridgeEnabled = enabled
	return saveSettings(settings)
}

// GetAgentAutoApproveDestructive returns whether the agent should skip approval
// prompts for destructive tool calls. Defaults to false.
func GetAgentAutoApproveDestructive() (bool, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return false, err
	}
	return settings.AgentAutoApproveDestructive, nil
}

// SetAgentAutoApproveDestructive sets the auto-approve preference for the agent.
func SetAgentAutoApproveDestructive(enabled bool) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.AgentAutoApproveDestructive = enabled
	return saveSettings(settings)
}

// GetAgentModel returns the user-selected model for the given provider.
// Returns empty string if no override is set (caller should fall back to provider default).
func GetAgentModel(provider string) (string, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	if settings.AgentProviderModels == nil {
		settings.AgentProviderModels = map[string]string{}
	}
	if model == "" {
		delete(settings.AgentProviderModels, provider)
	} else {
		settings.AgentProviderModels[provider] = model
	}
	return saveSettings(settings)
}

// GetShowTypeIcons returns whether type icons are shown in the browser.
// Defaults to true if not set.
func GetShowTypeIcons() (bool, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.ShowTypeIcons = &enabled
	return saveSettings(settings)
}

// GetShowFileTypeIcons returns whether file type icons are shown in the browser.
// Defaults to true if not set.
func GetShowFileTypeIcons() (bool, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.ShowFileTypeIcons = &enabled
	return saveSettings(settings)
}

// GetOpenTextFilesInClustta returns whether text files open in Clustta by default.
func GetOpenTextFilesInClustta() (bool, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.OpenTextFilesInClustta = &enabled
	return saveSettings(settings)
}

// GetCodeEditorPreferences returns persisted source editor preferences.
func GetCodeEditorPreferences() (CodeEditorPreferences, error) {
	userSettings, err := loadUserSettings()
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
	userSettings, err := loadUserSettings()
	if err != nil {
		return err
	}
	userSettings.CodeEditorPreferences = &preferences
	return saveSettings(userSettings)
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
	settings, err := loadUserSettings()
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

	if len(errors) > 0 {
		return fmt.Errorf("bookmark initialization had %d errors: %v", len(errors), errors)
	}

	return nil
}

func GetProjectDirectory() (string, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}

	bookmarkData, err := prepareDirectoryBookmark(dir)
	if err != nil {
		return err
	}
	settings.ProjectsDirBookmark = bookmarkData
	settings.ProjectsDir = dir
	return saveSettings(settings)
}

func GetSharedProjectDirectory() (string, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}

	bookmarkData, err := prepareDirectoryBookmark(dir)
	if err != nil {
		return err
	}
	settings.SharedProjectsDirBookmark = bookmarkData
	settings.SharedProjectsDir = dir

	return saveSettings(settings)
}

// GetWorkingDirectory returns the default location path (for backward compatibility)
// Deprecated: Use GetDefaultLocation() instead
func GetWorkingDirectory() (string, error) {
	defaultLoc, err := GetDefaultLocation()
	if err != nil {
		// Fallback to old behavior if no locations configured
		settings, err := loadUserSettings()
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
	// This now adds/updates the default location
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}

	if len(settings.ProjectLocations) == 0 {
		// No locations yet, create first one
		_, err := AddProjectLocation("Default", dir)
		return err
	}

	// Update default location
	defaultLoc, err := GetDefaultLocation()
	if err != nil {
		return err
	}

	return UpdateProjectLocation(defaultLoc.ID, defaultLoc.Name, dir)
}

func ToggleProjectGridView() error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.ProjectGridView = !settings.ProjectGridView
	return saveSettings(settings)
}

func IsProjectGridView() (bool, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return true, err
	}
	return settings.ProjectGridView, nil
}

func ToggleShowUntrackedProjects() error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.ShowUntrackedProjects = !settings.ShowUntrackedProjects
	return saveSettings(settings)
}

func IsShowUntrackedProjects() (bool, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return true, err
	}
	return settings.ShowUntrackedProjects, nil
}

func GetPinnedProjects(studioName string) ([]string, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return []string{}, err
	}

	if settings.PinnedProjects == nil {
		settings.PinnedProjects = make(map[string][]string)
	}

	if _, exists := settings.PinnedProjects[studioName]; !exists {
		settings.PinnedProjects[studioName] = []string{}
	}
	settings.PinnedProjects[studioName] = append(settings.PinnedProjects[studioName], projectId)
	err = saveSettings(settings)
	if err != nil {
		return []string{}, err
	}
	return settings.PinnedProjects[studioName], err
}

func GetRecentProjects(studioName string) ([]string, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return []string{}, err
	}

	// Initialize the map if it doesn't exist
	if settings.RecentProjects == nil {
		settings.RecentProjects = make(map[string][]string)
	}

	// Initialize the studio's project list if it doesn't exist
	if _, exists := settings.RecentProjects[studioName]; !exists {
		settings.RecentProjects[studioName] = []string{}
	}

	recentProjects := settings.RecentProjects[studioName]

	// Check if the project already exists in the list
	foundIndex := -1
	for i, id := range recentProjects {
		if id == projectId {
			foundIndex = i
			break
		}
	}

	// If project exists, remove it from its current position
	if foundIndex != -1 {
		recentProjects = append(recentProjects[:foundIndex], recentProjects[foundIndex+1:]...)
	}

	// Add the project to the top of the list
	recentProjects = append([]string{projectId}, recentProjects...)

	// Optional: Limit the size of the recent projects list (e.g., to 10 items)
	const maxRecentProjects = 10
	if len(recentProjects) > maxRecentProjects {
		recentProjects = recentProjects[:maxRecentProjects]
	}

	// Update the settings
	settings.RecentProjects[studioName] = recentProjects

	// Save settings
	err = saveSettings(settings)
	if err != nil {
		return []string{}, err
	}

	return settings.RecentProjects[studioName], nil
}

func ClearRecentProject() error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.RecentProjects = make(map[string][]string)
	return saveSettings(settings)
}

// GetStartupView returns the user's preferred initial view ("dashboard" by default).
func GetStartupView() (string, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.StartupView = normalized
	return saveSettings(settings)
}

// GetRecentFiles returns recently opened files/items capped at limit.
func GetRecentFiles(limit int) ([]RecentFileEntry, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return []RecentFileEntry{}, err
	}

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
	if err := saveSettings(settings); err != nil {
		return []RecentFileEntry{}, err
	}
	return updated, nil
}

// ClearRecentFiles clears locally recorded recent files.
func ClearRecentFiles() error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.RecentFiles = []RecentFileEntry{}
	return saveSettings(settings)
}

// RemoveRecentFile deletes a matching entry from locally tracked recent files.
func RemoveRecentFile(localPath string, id string) ([]RecentFileEntry, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return []RecentFileEntry{}, err
	}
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
	if err := saveSettings(settings); err != nil {
		return []RecentFileEntry{}, err
	}
	return filtered, nil
}

// GetFavoriteItems returns user-favorited assets/collections.
func GetFavoriteItems() ([]RecentFileEntry, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return []RecentFileEntry{}, err
	}
	if len(settings.FavoriteItems) == 0 {
		return []RecentFileEntry{}, nil
	}
	result := make([]RecentFileEntry, len(settings.FavoriteItems))
	copy(result, settings.FavoriteItems)
	return result, nil
}

// AddFavoriteItem adds or promotes an asset/collection to favorites.
func AddFavoriteItem(entry RecentFileEntry) ([]RecentFileEntry, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return []RecentFileEntry{}, err
	}
	filtered := make([]RecentFileEntry, 0, maxFavoriteItems)
	for _, existing := range settings.FavoriteItems {
		sameID := entry.ID != "" && existing.ID == entry.ID && existing.ProjectID == entry.ProjectID
		samePath := entry.LocalPath != "" && existing.LocalPath == entry.LocalPath
		if sameID || samePath {
			continue
		}
		filtered = append(filtered, existing)
	}
	updated := append([]RecentFileEntry{entry}, filtered...)
	if len(updated) > maxFavoriteItems {
		updated = updated[:maxFavoriteItems]
	}
	settings.FavoriteItems = updated
	if err := saveSettings(settings); err != nil {
		return []RecentFileEntry{}, err
	}
	return updated, nil
}

// RemoveFavoriteItem removes an asset/collection from favorites.
func RemoveFavoriteItem(id string, projectId string) ([]RecentFileEntry, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return []RecentFileEntry{}, err
	}
	filtered := make([]RecentFileEntry, 0, len(settings.FavoriteItems))
	for _, existing := range settings.FavoriteItems {
		sameID := id != "" && existing.ID == id && (projectId == "" || existing.ProjectID == projectId)
		if sameID {
			continue
		}
		filtered = append(filtered, existing)
	}
	settings.FavoriteItems = filtered
	if err := saveSettings(settings); err != nil {
		return []RecentFileEntry{}, err
	}
	return filtered, nil
}

func GetAllPinnedProjects() (map[string][]string, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return []PinnedProjectEntry{}, err
	}
	updated := make([]PinnedProjectEntry, 0, len(settings.PinnedProjectEntries)+1)
	replaced := false
	for _, existing := range settings.PinnedProjectEntries {
		if !isProjectPinnedInSettings(settings, existing.StudioName, existing.ID) {
			continue
		}
		if existing.ID == entry.ID && existing.StudioName == entry.StudioName {
			updated = append(updated, entry)
			replaced = true
			continue
		}
		updated = append(updated, existing)
	}
	if !replaced && isProjectPinnedInSettings(settings, entry.StudioName, entry.ID) {
		updated = append(updated, entry)
	}
	settings.PinnedProjectEntries = updated
	if err := saveSettings(settings); err != nil {
		return []PinnedProjectEntry{}, err
	}
	return updated, nil
}

func UnpinProject(studioName string, projectId string) ([]string, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return []string{}, err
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
	err = saveSettings(settings)
	if err != nil {
		return []string{}, err
	}
	return settings.PinnedProjects[studioName], err
}

func AddStudio(studio Studio) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	settings.Studios = append(settings.Studios, studio)
	return saveSettings(settings)
}

func GetStudios() ([]Studio, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return []Studio{}, err
	}

	projectsPath, err := GetProjectDirectory()
	if err != nil {
		return settings.Studios, err
	}
	personal := Studio{
		Name:   "Personal",
		Url:    projectsPath,
		AltUrl: "",
	}

	// Handle based on auth mode
	authMode := auth_service.GetActiveAuthMode()

	switch authMode {
	case auth_service.AuthModeOffline:
		// Offline mode: only Personal studio, no network calls
		settings.Studios = []Studio{personal}
		err = saveSettings(settings)
		if err != nil {
			return settings.Studios, err
		}
		return settings.Studios, nil

	case auth_service.AuthModeStudio:
		// Studio mode: only the private server studio (no Personal)
		accountToken, err := auth_service.GetActiveAccountToken()
		if err != nil {
			return []Studio{}, fmt.Errorf("failed to get account token: %w", err)
		}

		// Fetch studio info from the private server
		studioInfo, err := studio_service.GetStudioInfo(accountToken.AuthHost)
		if err != nil {
			// If we can't get studio info, use fallback with auth host
			privateStudio := Studio{
				Id:          accountToken.StudioId,
				Name:        "Private Studio",
				Url:         accountToken.AuthHost,
				AltUrl:      "",
				Active:      true,
				HostingMode: "private",
			}
			settings.Studios = []Studio{privateStudio}
		} else {
			privateStudio := Studio{
				Id:            studioInfo.Id,
				Name:          studioInfo.Name,
				Url:           studioInfo.Url,
				AltUrl:        studioInfo.AltUrl,
				Active:        true,
				HostingMode:   "private",
				ProjectSchema: studioInfo.ProjectSchema,
				API:           studioInfo.API,
				Capabilities:  studioInfo.Capabilities,
			}
			// If name is empty, use a default
			if privateStudio.Name == "" {
				privateStudio.Name = "Private Studio"
			}
			settings.Studios = []Studio{privateStudio}
		}

		err = saveSettings(settings)
		if err != nil {
			return settings.Studios, err
		}
		return settings.Studios, nil

	default: // AuthModeGlobal
		// Global mode: fetch studios from api.clustta.com (existing behavior)
		if len(settings.Studios) == 0 {
			settings.Studios = append(settings.Studios, personal)
		}

		userStudios, err := studio_service.GetUserStudios()
		if err != nil {
			return settings.Studios, nil
		}

		settings.Studios = []Studio{personal}

		for _, userStudio := range userStudios {
			studioUsers, err := studio_service.GetStudioUsers(userStudio.Id)
			if err != nil {
				return settings.Studios, nil
			}
			studio := Studio{
				Id:          userStudio.Id,
				Name:        userStudio.Name,
				Url:         userStudio.URL,
				AltUrl:      userStudio.AltURL,
				Active:      flexBool(userStudio.Active),
				HostingMode: userStudio.HostingMode,
				API:         userStudio.API,
				Users:       studioUsers,
			}
			settings.Studios = append(settings.Studios, studio)
		}

		err = saveSettings(settings)
		if err != nil {
			return settings.Studios, err
		}
		return settings.Studios, nil
	}
}

func GetProjectWorkspaces(projectId string) ([]interface{}, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	if settings.CodeEditorSessions == nil {
		settings.CodeEditorSessions = make(map[string]CodeEditorSession)
	}
	settings.CodeEditorSessions[projectId] = session
	return saveSettings(settings)
}

func AddProjectWorkspace(projectId string, workspaceData interface{}) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}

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
	return saveSettings(settings)
}

func RemoveProjectWorkspace(projectId string, workspaceName string) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	projectWorkspaces := settings.WorkSpaces[projectId]
	for i, workspace := range projectWorkspaces {
		if workspaceName == workspace.(map[string]interface{})["name"] {
			projectWorkspaces = append(projectWorkspaces[:i], projectWorkspaces[i+1:]...)
			break
		}
	}
	settings.WorkSpaces[projectId] = projectWorkspaces
	return saveSettings(settings)
}

// UpdateProjectWorkspace replaces an existing workspace configuration by name.
func UpdateProjectWorkspace(projectId string, workspaceName string, workspaceData interface{}) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}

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
			return saveSettings(settings)
		}
	}

	return fmt.Errorf("workspace %s not found in project %s", workspaceName, projectId)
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

// loadIntegrationSecrets reads access/refresh tokens for an integration from
// the OS keyring. Returns empty values (no error) if nothing is stored.
func loadIntegrationSecrets(integrationId string) (string, string, error) {
	raw, err := keyring.Get(integrationKeyringService, integrationId)
	if err != nil {
		// keyring.ErrNotFound is the typical case for "never stored".
		return "", "", nil
	}
	var payload integrationKeyringPayload
	if jsonErr := json.Unmarshal([]byte(raw), &payload); jsonErr != nil {
		return "", "", jsonErr
	}
	return payload.AccessToken, payload.RefreshToken, nil
}

// storeIntegrationSecrets writes access/refresh tokens to the OS keyring.
// If both are empty, the entry is removed.
func storeIntegrationSecrets(integrationId, accessToken, refreshToken string) error {
	if accessToken == "" && refreshToken == "" {
		_ = keyring.Delete(integrationKeyringService, integrationId)
		return nil
	}
	payload, err := json.Marshal(integrationKeyringPayload{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	})
	if err != nil {
		return err
	}
	return keyring.Set(integrationKeyringService, integrationId, string(payload))
}

// GetIntegrationCredential retrieves integration credentials for an integration.
// Credentials are stored per user per integration (not per project).
// Secrets (access/refresh tokens) live in the OS keyring; the rest of the
// metadata lives in settings.json. This function rejoins the two halves.
func GetIntegrationCredential(integrationId string) (IntegrationCredential, error) {
	settings, err := loadUserSettings()
	if err != nil {
		return IntegrationCredential{}, err
	}

	cred, exists := IntegrationCredential{}, false
	if settings.IntegrationCreds != nil {
		cred, exists = settings.IntegrationCreds[integrationId]
	}
	if !exists {
		// Some integrations (e.g. agent ollama provider) only store the provider
		// name in ApiUrl with no token. Surface "not found" only if we genuinely
		// have nothing in either location.
		access, refresh, _ := loadIntegrationSecrets(integrationId)
		if access == "" && refresh == "" {
			return IntegrationCredential{}, fmt.Errorf("no credentials found for %s", integrationId)
		}
		cred.IntegrationId = integrationId
		cred.AccessToken = access
		cred.RefreshToken = refresh
		return cred, nil
	}

	// Hydrate secrets from keyring. Fall back to whatever is in settings (legacy
	// installs may still have the token stored in JSON until next SaveIntegrationCredential).
	access, refresh, _ := loadIntegrationSecrets(integrationId)
	if access != "" {
		cred.AccessToken = access
	}
	if refresh != "" {
		cred.RefreshToken = refresh
	}
	return cred, nil
}

// SaveIntegrationCredential saves or updates integration credentials.
// Secrets go to the OS keyring; the rest of the metadata is persisted in
// settings.json with the secret fields blanked out.
func SaveIntegrationCredential(cred IntegrationCredential) error {
	if err := storeIntegrationSecrets(cred.IntegrationId, cred.AccessToken, cred.RefreshToken); err != nil {
		return fmt.Errorf("failed to store integration secrets in keyring: %w", err)
	}

	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	if settings.IntegrationCreds == nil {
		settings.IntegrationCreds = make(map[string]IntegrationCredential)
	}

	stored := cred
	stored.AccessToken = ""
	stored.RefreshToken = ""
	settings.IntegrationCreds[cred.IntegrationId] = stored
	return saveSettings(settings)
}

// DeleteIntegrationCredential deletes integration credentials for an integration.
// Removes both the keyring entry and the settings.json metadata.
func DeleteIntegrationCredential(integrationId string) error {
	_ = keyring.Delete(integrationKeyringService, integrationId)

	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	if settings.IntegrationCreds == nil {
		return nil
	}
	delete(settings.IntegrationCreds, integrationId)
	return saveSettings(settings)
}

// ========== Dependency Preset Management ==========

// GetProjectDependencyPresets retrieves all dependency presets for a project.
func GetProjectDependencyPresets(projectId string) ([]interface{}, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}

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
	return saveSettings(settings)
}

// RemoveDependencyPreset removes a dependency preset from a project.
func RemoveDependencyPreset(projectId string, presetName string) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	projectPresets := settings.DependencyPresets[projectId]
	for i, preset := range projectPresets {
		if presetName == preset.(map[string]interface{})["name"] {
			projectPresets = append(projectPresets[:i], projectPresets[i+1:]...)
			break
		}
	}
	settings.DependencyPresets[projectId] = projectPresets
	return saveSettings(settings)
}

// UpdateDependencyPreset updates an existing dependency preset.
func UpdateDependencyPreset(projectId string, presetName string, updatedPreset interface{}) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	projectPresets := settings.DependencyPresets[projectId]
	for i, preset := range projectPresets {
		if presetName == preset.(map[string]interface{})["name"] {
			projectPresets[i] = updatedPreset
			break
		}
	}
	settings.DependencyPresets[projectId] = projectPresets
	return saveSettings(settings)
}

// ========== Ignore List Preset Management ==========

// GetIgnoreListPresets retrieves all user-defined ignore list presets.
// Returns a map of preset name to its list of ignore patterns.
func GetIgnoreListPresets() (map[string][]string, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	if settings.IgnoreListPresets == nil {
		settings.IgnoreListPresets = make(map[string][]string)
	}
	if entries == nil {
		entries = []string{}
	}
	settings.IgnoreListPresets[name] = entries
	return saveSettings(settings)
}

// RemoveIgnoreListPreset deletes an ignore list preset by name.
func RemoveIgnoreListPreset(name string) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}
	if settings.IgnoreListPresets == nil {
		return nil
	}
	delete(settings.IgnoreListPresets, name)
	return saveSettings(settings)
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

	s, err := loadUserSettings()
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
	settings, err := loadUserSettings()
	if err != nil {
		return []ProjectLocation{}, err
	}

	// Auto-migrate if needed
	if len(settings.ProjectLocations) == 0 && settings.WorkingDir != "" {
		err = migrateWorkingDirectory()
		if err != nil {
			return []ProjectLocation{}, err
		}
		// Reload settings after migration
		settings, err = loadUserSettings()
		if err != nil {
			return []ProjectLocation{}, err
		}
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
	settings, err := loadUserSettings()
	if err != nil {
		return ProjectLocation{}, err
	}

	// Auto-migrate if needed
	if len(settings.ProjectLocations) == 0 && settings.WorkingDir != "" {
		err = migrateWorkingDirectory()
		if err != nil {
			return ProjectLocation{}, err
		}
		settings, err = loadUserSettings()
		if err != nil {
			return ProjectLocation{}, err
		}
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
	settings, err := loadUserSettings()
	if err != nil {
		return ProjectLocation{}, err
	}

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

	err = saveSettings(settings)
	if err != nil {
		return ProjectLocation{}, err
	}

	return newLocation, nil
}

// RemoveProjectLocation removes a project location by ID
func RemoveProjectLocation(locationID string) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}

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

			return saveSettings(settings)
		}
	}

	return fmt.Errorf("location with ID %s not found", locationID)
}

// UpdateProjectLocation updates an existing project location
func UpdateProjectLocation(locationID, name, path string) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}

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

			return saveSettings(settings)
		}
	}

	return fmt.Errorf("location with ID %s not found", locationID)
}

// SetDefaultLocation sets a location as the default
func SetDefaultLocation(locationID string) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}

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

	return saveSettings(settings)
}

// AssignProjectToLocation assigns a project to a specific location
func AssignProjectToLocation(projectID, locationID string) error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}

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
			return saveSettings(settings)
		}
	}

	return fmt.Errorf("location with ID %s not found", locationID)
}

// GetProjectLocation returns the location ID for a project
func GetProjectLocation(projectID string) (string, error) {
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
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
	settings, err := loadUserSettings()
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

	settings, err := loadUserSettings()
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

// migrateWorkingDirectory migrates old WorkingDirectory setting to ProjectLocations
func migrateWorkingDirectory() error {
	settings, err := loadUserSettings()
	if err != nil {
		return err
	}

	// Check if migration needed
	if len(settings.ProjectLocations) == 0 && settings.WorkingDir != "" {
		log.Printf("Migrating WorkingDirectory to ProjectLocations: %s", settings.WorkingDir)

		location := ProjectLocation{
			ID:         "1",
			Name:       "Default",
			Path:       settings.WorkingDir,
			IsDefault:  true,
			ProjectIDs: []string{},
		}

		// Create bookmark if macOS
		if runtime.GOOS == "darwin" {
			bookmarkData, err := CreateBookmarkFromPath(settings.WorkingDir)
			if err != nil {
				log.Printf("Failed to create bookmark during migration: %v", err)
			}
			location.Bookmark = bookmarkData
		}

		settings.ProjectLocations = []ProjectLocation{location}
		settings.DefaultLocationID = location.ID

		// Clear old fields
		settings.WorkingDir = ""
		settings.WorkingDirBookmark = nil

		return saveSettings(settings)
	}

	return nil
}
