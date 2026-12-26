//go:build !windows

package services

// forceWindowForeground is a no-op outside Windows.
func forceWindowForeground(_ focusableWindow) {}
