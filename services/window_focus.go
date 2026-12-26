package services

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const mainWindowName = "main"

type focusableWindow interface {
	IsMinimised() bool
	UnMinimise()
	Show() application.Window
	Focus()
	NativeWindow() unsafe.Pointer
}

// FocusMainWindow restores, shows, and brings the main window to the foreground.
func FocusMainWindow() {
	app := application.Get()
	if app == nil {
		return
	}
	window, _ := app.Window.GetByName(mainWindowName)
	BringWindowToFront(window)
}

// BringWindowToFront restores, shows, and focuses the given window.
func BringWindowToFront(window application.Window) {
	bringWindowToFront(window, forceWindowForeground)
}

func bringWindowToFront(window focusableWindow, forceForeground func(focusableWindow)) {
	if window == nil {
		return
	}
	if window.IsMinimised() {
		window.UnMinimise()
	}
	window.Show()
	window.Focus()
	if forceForeground != nil {
		forceForeground(window)
	}
}
