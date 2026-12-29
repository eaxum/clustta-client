package main

import (
	"clustta/internal/bridge"
	mcpserver "clustta/internal/bridge/mcp"
	"clustta/internal/extensions"
	"clustta/internal/integrations"
	"clustta/internal/project_index"
	"clustta/internal/repository"
	"clustta/internal/settings"
	"clustta/services"
	"crypto/sha256"
	"embed"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var trayIcon []byte

var app *application.App

const (
	projectFileExtension   = ".clst"
	extensionFileExtension = ".clx"
	openProjectFileEvent   = "open-project-file"
	openExtensionFileEvent = "open-extension-file"
	singleInstanceUniqueID = "com.clustta.clustta.single-instance"
)

func singleInstanceWindowNames(uniqueID string) (string, string) {
	base := "wails-app-" + uniqueID
	return base + "-sic", base + "-siw"
}

func associatedFileEvent(filePath string) string {
	switch strings.ToLower(filepath.Ext(filePath)) {
	case projectFileExtension:
		return openProjectFileEvent
	case extensionFileExtension:
		return openExtensionFileEvent
	default:
		return ""
	}
}

// handleDeepLink preserves existing deep-link call sites through one dispatcher.
func handleDeepLink(rawURL string) {
	if err := services.DispatchDeepLink(rawURL); err != nil {
		log.Printf("Failed to dispatch deep link: %v", err)
	}
}

// InitializeFullscreenMonitoring starts fullscreen state monitoring for the application window.
// Logs warnings if monitoring cannot be started.
func InitializeFullscreenMonitoring() {
	err := StartFullscreenMonitoring("Clustta")
	if err != nil {
		fmt.Printf("Warning: Could not start fullscreen monitoring: %v\n", err)
	} else {
		fmt.Println("Manually started fullscreen monitoring for window 'main'")
	}
}

// generateEncryptionKey generates a machine-specific encryption key for single-instance IPC.
func generateEncryptionKey() [32]byte {
	hostname, _ := os.Hostname()
	u, _ := user.Current()
	username := ""
	if u != nil {
		username = u.Username
	}
	seed := "clustta-single-instance:" + hostname + ":" + username
	return sha256.Sum256([]byte(seed))
}

var fsServiceInstance *services.FSService

// createFSService initializes FSService with a file system watcher.
// Stores reference globally and starts watching for file system events.
func createFSService() *services.FSService {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Printf("Failed to create file watcher: %v", err)
		return &services.FSService{}
	}

	fsService := &services.FSService{
		Watcher: watcher,
	}

	fsServiceInstance = fsService
	fsService.StartWatching()

	return fsService
}

func main() {
	launchStart := time.Now()
	if extensions.IsHostProcess(os.Args[1:]) {
		if err := extensions.RunHost(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	services.ConfigureBridgeLifecycle(bridge.Start, bridge.Stop)
	registerInstalledExtensions()

	logFile, err := settings.GetLogPath()
	if err != nil {
		log.Fatal(err)
	}

	// Create console writer to capture logs for frontend debug console
	consoleWriter, err := NewConsoleWriter(logFile)
	if err != nil {
		log.Fatal(err)
	}

	// Redirect Go's standard log package to console writer
	log.SetOutput(consoleWriter)
	log.SetFlags(0) // Remove default timestamp since we add our own

	// Capture stdout (fmt.Printf etc.) and send to debug console
	consoleWriter.CaptureStdout()

	logger, err := NewFileLogger(logFile)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("[startup] logger ready: %dms", time.Since(launchStart).Milliseconds())

	// Start the bridge HTTP server if the user has enabled it
	bridgeEnabled, err := settings.GetBridgeEnabled()
	log.Printf("Bridge enabled: %v (err: %v)", bridgeEnabled, err)
	if err == nil && bridgeEnabled {
		mcpserver.MountDefault()
		bridge.Start()
	}
	defer projectindex.Reset()
	defer bridge.Stop()

	var singleInstanceOpt *application.SingleInstanceOptions = nil

	// macOS handles single-instance natively via app bundle.
	// Flatpak sandboxes the app per D-Bus session, making this redundant.
	isFlatpak := false
	if _, err := os.Stat("/.flatpak-info"); err == nil {
		isFlatpak = true
	}

	if runtime.GOOS != "darwin" && !isFlatpak {
		singleInstanceOpt = &application.SingleInstanceOptions{
			UniqueID:      singleInstanceUniqueID,
			EncryptionKey: generateEncryptionKey(),
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				services.FocusMainWindow()
				log.Printf("Second instance launched with args: %v\n", data.Args)
				log.Printf("Working directory: %s\n", data.WorkingDir)
				if data.AdditionalData != nil {
					log.Printf("Additional data: %v\n", data.AdditionalData)
				}

				// Forward associated files from the second instance to the frontend.
				for _, arg := range data.Args {
					if eventName := associatedFileEvent(arg); eventName != "" {
						log.Printf("Second instance opened with associated file: %s", arg)
						app.Event.Emit(eventName, arg)
						break
					}
					if strings.HasPrefix(strings.ToLower(arg), "clustta://") {
						handleDeepLink(arg)
						break
					}
				}
			},
			AdditionalData: map[string]string{
				"launchtime": time.Now().Local().String(),
			},
		}
	}

	if singleInstanceOpt != nil {
		allowRunningInstanceForeground(singleInstanceUniqueID)
	}

	app = application.New(application.Options{
		Name:             "clustta",
		Description:      "Version control, Asset management and Collaboration",
		LogLevel:         slog.LevelError,
		Logger:           logger,
		SingleInstance:   singleInstanceOpt,
		FileAssociations: []string{projectFileExtension, extensionFileExtension},
		Services: append([]application.Service{
			application.NewService(&services.AccountService{}),
			application.NewService(&services.ActivityService{}),
			application.NewService(&services.AgentService{}),
			application.NewService(&services.AppService{}),
			application.NewService(&services.AssetService{}),
			application.NewService(&services.AuthService{}),
			application.NewService(&services.CheckpointService{}),
			application.NewService(&services.ClipboardService{}),
			application.NewService(&services.CollaboratorService{}),
			application.NewService(&services.CollectionService{}),
			application.NewService(&services.DashboardService{}),
			application.NewService(&services.DependencyTypeService{}),
			application.NewService(&services.DeploymentService{}),
			application.NewService(&services.DialogService{}),
			application.NewService(&services.EntitlementService{}),
			application.NewService(&services.ExtensionService{}),
			application.NewService(&services.ExportService{}),
			application.NewService(&services.DragOutService{}),
			application.NewService(createFSService()),
			application.NewService(&services.ImportService{}),
			application.NewService(&services.IntegrationService{}),
			application.NewService(&services.LogService{}),
			application.NewService(&services.ProfileService{}),
			application.NewService(&services.ProjectService{}),
			application.NewService(&services.SettingsService{}),
			application.NewService(&services.ShareService{}),
			application.NewService(&services.StatusService{}),
			application.NewService(&services.StudioService{}),
			application.NewService(&services.StudioIntegrationService{}),
			application.NewService(&services.SyncService{}),
			application.NewService(&services.TagService{}),
			application.NewService(&services.TemplateService{}),
			application.NewService(&services.TrashService{}),
			application.NewService(&services.UpdateService{}),
			application.NewService(&services.UserService{}),
			application.NewService(&services.WorkflowService{}),
		}, runnerServices()...),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	// Listen for file open events from registered file associations.
	// Buffer the path for the frontend to retrieve after initialization.
	app.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(event *application.ApplicationEvent) {
		filePath := event.Context().Filename()
		log.Printf("Application opened with file: %s", filePath)
		eventName := associatedFileEvent(filePath)
		if eventName == "" {
			log.Printf("Ignoring unsupported associated file: %s", filePath)
			return
		}
		services.SetPendingOpenFile(filePath)
		app.Event.Emit(eventName, filePath)
	})

	// Listen for URL open events (deep links like clustta://invite?studio=...)
	// Handles cold launch on all platforms and macOS warm launch via Apple Events.
	app.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(event *application.ApplicationEvent) {
		rawURL := event.Context().URL()
		log.Printf("Application launched with URL: %s", rawURL)
		handleDeepLink(rawURL)
	})

	projectindex.SetPowerSearchInvalidationHandler(func() {
		app.Event.Emit("power-search-invalidated")
	})
	defer projectindex.SetPowerSearchInvalidationHandler(nil)

	if fsServiceInstance != nil {
		fsServiceInstance.SetApp(app)
	}

	if runtime.GOOS == "darwin" {
		menu := application.NewMenu()

		openURLDefault := func(url string) {
			exec.Command("open", url).Start()
		}

		fileMenu := menu.AddSubmenu("File")
		fileMenu.Add("Quit").SetAccelerator("Cmd+Q").OnClick(func(ctx *application.Context) {
			app.Quit()
		})

		helpMenu := menu.AddSubmenu("Help")
		helpMenu.Add("Learn More").OnClick(func(ctx *application.Context) {
			openURLDefault("https://docs.clustta.com")
		})

		app.Menu.SetApplicationMenu(menu)
	}

	frameless := runtime.GOOS != "darwin"

	var modifier string
	switch runtime.GOOS {
	case "darwin":
		modifier = "cmd"
	default:
		modifier = "ctrl"
	}

	keyBindings := map[string]func(window application.Window){
		"F2": func(window application.Window) {
			app.Event.Emit("rename-item")
		},
		"F3": func(window application.Window) {
			app.Event.Emit("search")
		},
		"F5": func(window application.Window) {
			app.Event.Emit("reload-view")
		},
		"return": func(window application.Window) {
			app.Event.Emit("enter-item")
		},
		"shift+delete": func(window application.Window) {
			app.Event.Emit("delete-item")
		},
		"delete": func(window application.Window) {
			app.Event.Emit("free-item-space")
		},
	}

	keyBindings[modifier+"+F2"] = func(window application.Window) {
		app.Event.Emit("edit-item")
	}
	keyBindings[modifier+"+n"] = func(window application.Window) {
		app.Event.Emit("new-project")
	}
	keyBindings[modifier+"+alt+s"] = func(window application.Window) {
		app.Event.Emit("sync-project")
	}
	keyBindings[modifier+"+shift+c"] = func(window application.Window) {
		app.Event.Emit("add-checkpoint")
	}
	keyBindings[modifier+"+k"] = func(window application.Window) {
		app.Event.Emit("new-collection")
	}
	keyBindings[modifier+"+t"] = func(window application.Window) {
		app.Event.Emit("new-asset")
	}
	keyBindings[modifier+"+l"] = func(window application.Window) {
		app.Event.Emit("new-web-link")
	}
	keyBindings[modifier+"+g"] = func(window application.Window) {
		app.Event.Emit("group-items")
	}
	keyBindings[modifier+"+c"] = func(window application.Window) {
		app.Event.Emit("copy-items")
	}
	keyBindings[modifier+"+x"] = func(window application.Window) {
		app.Event.Emit("cut-items")
	}
	keyBindings[modifier+"+v"] = func(window application.Window) {
		app.Event.Emit("paste-items")
	}
	keyBindings[modifier+"+d"] = func(window application.Window) {
		app.Event.Emit("duplicate-asset")
	}
	keyBindings[modifier+"+u"] = func(window application.Window) {
		app.Event.Emit("toggle-ui-lock")
	}
	keyBindings[modifier+"+e"] = func(window application.Window) {
		app.Event.Emit("toggle-extensions")
	}
	keyBindings[modifier+"+p"] = func(window application.Window) {
		app.Event.Emit("toggle-path-visibility")
	}
	keyBindings[modifier+"+shift+h"] = func(window application.Window) {
		app.Event.Emit("collapse-all")
	}
	keyBindings[modifier+"+f"] = func(window application.Window) {
		app.Event.Emit("fetch-item")
	}
	keyBindings[modifier+"+shift+f"] = func(window application.Window) {
		app.Event.Emit("build-with-dependencies")
	}
	keyBindings[modifier+"+i"] = func(window application.Window) {
		app.Event.Emit("toggle-agent-console")
	}
	registerRunnerKeyBinding(keyBindings, modifier)

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "Clustta",
		Frameless:        frameless,
		Height:           734,
		Width:            1280,
		MinHeight:        734,
		MinWidth:         1280,
		EnableFileDrop:   true,
		BackgroundColour: application.NewRGB(0, 0, 0),

		Mac: application.MacWindow{
			Backdrop: application.MacBackdropTranslucent,
			TitleBar: application.MacTitleBar{
				AppearsTransparent:   true,
				Hide:                 false,
				HideTitle:            true,
				FullSizeContent:      true,
				UseToolbar:           true,
				HideToolbarSeparator: false,
				ToolbarStyle:         application.MacToolbarStyleUnifiedCompact,
			},
		},
		Windows: application.WindowsWindow{
			DisableFramelessWindowDecorations: false,
		},
		KeyBindings:    keyBindings,
		BackgroundType: application.BackgroundTypeSolid,
		URL:            "/",
	})

	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {

		files := event.Context().DroppedFiles()
		details := event.Context().DropTargetDetails()

		log.Printf("Files dropped: %v", event)
		if details != nil {
			log.Printf("Drop target: id=%s, classes=%v, x=%d, y=%d",
				details.ElementID, details.ClassList, details.X, details.Y)
		}

		app.Event.Emit("files-dropped", map[string]any{
			"files":   files,
			"details": details,
		})
	})

	window.OnWindowEvent(events.Common.WindowFocus, func(event *application.WindowEvent) {
		app.Event.Emit("window-focused", nil)
	})

	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		minimizeOnClose, err := settings.GetMinimizeOnClose()
		if err != nil {
			log.Printf("Failed to get minimize on close setting: %v", err)
			minimizeOnClose = true
		}
		if minimizeOnClose {
			window.Hide()
			e.Cancel()
		}
	})

	// System tray icon with context menu
	systemTray := app.SystemTray.New()
	systemTray.SetIcon(trayIcon)

	trayMenu := app.NewMenu()
	trayMenu.Add("Show Clustta").OnClick(func(ctx *application.Context) {
		services.BringWindowToFront(window)
	})
	trayMenu.AddSeparator()
	trayMenu.Add("Quit").OnClick(func(ctx *application.Context) {
		app.Quit()
	})
	systemTray.SetMenu(trayMenu)

	systemTray.OnClick(func() {
		services.BringWindowToFront(window)
	})

	var templateInitOnce sync.Once
	app.Event.On("frontend-ready", func(event *application.CustomEvent) {
		log.Printf("[startup] frontend-ready: %dms", time.Since(launchStart).Milliseconds())
		if runtime.GOOS == "darwin" {
			InitializeFullscreenMonitoring()
		}
		templateInitOnce.Do(func() {
			go func() {
				if err := repository.EnsureDefaultTemplatesInitialized(); err != nil {
					log.Printf("Warning: Failed to initialize default templates: %v", err)
				} else {
					log.Println("Default project templates initialized successfully")
				}
			}()
		})
	})

	if runtime.GOOS == "darwin" {
		settingsFile, err := settings.GetUserSettingsPath()
		if err != nil {
			log.Printf("Failed to get user settings path: %v", err)
		}

		if settingsFile != "" {
			err = settings.InitializeBookmarks()
			if err != nil {
				log.Printf("Failed to initialize bookmarks: %v", err)
			}
		}
	}

	// Listen for frontend ready signal to flush buffered logs
	app.Event.On("debug-console-ready", func(event *application.CustomEvent) {
		if cw := GetConsoleWriter(); cw != nil {
			cw.SetFrontendReady()
		}
	})

	log.Printf("[startup] calling app.Run: %dms", time.Since(launchStart).Milliseconds())
	err = app.Run()

	if err != nil {
		log.Fatal(err)
	}
}

func registerInstalledExtensions() {
	root, err := settings.GetExtensionsPath()
	if err != nil {
		log.Printf("Extension directory unavailable: %v", err)
		return
	}
	manager, err := extensions.NewManager(root)
	if err != nil {
		log.Printf("Extension manager unavailable: %v", err)
		return
	}
	installed, err := manager.List()
	if err != nil {
		log.Printf("Installed extensions unavailable: %v", err)
		return
	}
	for _, extension := range installed {
		if !extension.Enabled || extension.ValidationError != "" {
			continue
		}
		client, err := integrations.NewExtensionClient(extension.Path)
		if err != nil {
			log.Printf("Extension %s failed registration: %v", extension.Manifest.ID, err)
			continue
		}
		integrations.Register(client)
	}
}
