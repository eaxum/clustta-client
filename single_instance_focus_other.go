//go:build !windows

package main

// allowRunningInstanceForeground is a no-op outside Windows.
func allowRunningInstanceForeground(_ string) {}
