//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	singleInstanceUser32           = windows.NewLazySystemDLL("user32.dll")
	procFindWindowW                = singleInstanceUser32.NewProc("FindWindowW")
	procSingleInstanceGetWindowPID = singleInstanceUser32.NewProc("GetWindowThreadProcessId")
	procAllowSetForegroundWindow   = singleInstanceUser32.NewProc("AllowSetForegroundWindow")
)

// allowRunningInstanceForeground grants foreground rights to an already-running primary instance.
func allowRunningInstanceForeground(uniqueID string) {
	if uniqueID == "" {
		return
	}
	className, windowName := singleInstanceWindowNames(uniqueID)
	classPtr, err := windows.UTF16PtrFromString(className)
	if err != nil {
		return
	}
	windowPtr, err := windows.UTF16PtrFromString(windowName)
	if err != nil {
		return
	}
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(classPtr)), uintptr(unsafe.Pointer(windowPtr)))
	if hwnd == 0 {
		return
	}
	var pid uint32
	procSingleInstanceGetWindowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return
	}
	procAllowSetForegroundWindow.Call(uintptr(pid))
}
