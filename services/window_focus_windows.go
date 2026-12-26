//go:build windows

package services

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

const (
	swRestore     = 9
	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpShowWindow = 0x0040
)

var (
	hwndTopmost   = ^uintptr(0)
	hwndNoTopmost = ^uintptr(1)

	focusUser32                       = windows.NewLazySystemDLL("user32.dll")
	procGetForegroundWindow           = focusUser32.NewProc("GetForegroundWindow")
	procFocusGetWindowThreadProcessId = focusUser32.NewProc("GetWindowThreadProcessId")
	procAttachThreadInput             = focusUser32.NewProc("AttachThreadInput")
	procIsIconic                      = focusUser32.NewProc("IsIconic")
	procShowWindow                    = focusUser32.NewProc("ShowWindow")
	procBringWindowToTop              = focusUser32.NewProc("BringWindowToTop")
	procSetForegroundWindow           = focusUser32.NewProc("SetForegroundWindow")
	procSetActiveWindow               = focusUser32.NewProc("SetActiveWindow")
	procSetWindowPos                  = focusUser32.NewProc("SetWindowPos")
)

// forceWindowForeground uses Win32 fallbacks when SetForegroundWindow is blocked by OS focus rules.
func forceWindowForeground(window focusableWindow) {
	if window == nil || application.Get() == nil {
		return
	}
	hwnd := uintptr(window.NativeWindow())
	if hwnd == 0 {
		return
	}
	application.InvokeSync(func() {
		forceHWNDForeground(hwnd)
	})
	if getForegroundWindow() == hwnd {
		window.Focus()
	}
}

func forceHWNDForeground(hwnd uintptr) {
	if getForegroundWindow() == hwnd {
		return
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	}

	fgHwnd := getForegroundWindow()
	targetThread, _, _ := procFocusGetWindowThreadProcessId.Call(hwnd, 0)
	var fgThread uintptr
	if fgHwnd != 0 {
		fgThread, _, _ = procFocusGetWindowThreadProcessId.Call(fgHwnd, 0)
	}

	if fgThread != 0 && fgThread != targetThread {
		if attached, _, _ := procAttachThreadInput.Call(targetThread, fgThread, 1); attached != 0 {
			defer procAttachThreadInput.Call(targetThread, fgThread, 0)
		}
	}

	procBringWindowToTop.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)
	procSetActiveWindow.Call(hwnd)

	if getForegroundWindow() == hwnd {
		return
	}

	flags := uintptr(swpNoMove | swpNoSize | swpShowWindow)
	procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, flags)
	procSetWindowPos.Call(hwnd, hwndNoTopmost, 0, 0, 0, 0, flags)
	procSetForegroundWindow.Call(hwnd)
}

func getForegroundWindow() uintptr {
	hwnd, _, _ := procGetForegroundWindow.Call()
	return hwnd
}
