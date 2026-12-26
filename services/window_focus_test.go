package services

import (
	"slices"
	"testing"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type fakeFocusableWindow struct {
	minimised bool
	calls     []string
}

func (f *fakeFocusableWindow) IsMinimised() bool {
	return f.minimised
}

func (f *fakeFocusableWindow) UnMinimise() {
	f.calls = append(f.calls, "unminimise")
}

func (f *fakeFocusableWindow) Show() application.Window {
	f.calls = append(f.calls, "show")
	return nil
}

func (f *fakeFocusableWindow) Focus() {
	f.calls = append(f.calls, "focus")
}

func (f *fakeFocusableWindow) NativeWindow() unsafe.Pointer {
	return nil
}

func TestBringWindowToFront(t *testing.T) {
	t.Run("nil window is a no-op", func(t *testing.T) {
		forced := false
		bringWindowToFront(nil, func(_ focusableWindow) {
			forced = true
		})
		if forced {
			t.Fatal("expected forceForeground not to be called for nil window")
		}
	})

	t.Run("minimised window restores before showing and focusing", func(t *testing.T) {
		win := &fakeFocusableWindow{minimised: true}
		bringWindowToFront(win, func(_ focusableWindow) {
			win.calls = append(win.calls, "force")
		})
		expected := []string{"unminimise", "show", "focus", "force"}
		if !slices.Equal(win.calls, expected) {
			t.Fatalf("calls = %v, expected %v", win.calls, expected)
		}
	})

	t.Run("non-minimised window skips restore", func(t *testing.T) {
		win := &fakeFocusableWindow{minimised: false}
		bringWindowToFront(win, func(_ focusableWindow) {
			win.calls = append(win.calls, "force")
		})
		expected := []string{"show", "focus", "force"}
		if !slices.Equal(win.calls, expected) {
			t.Fatalf("calls = %v, expected %v", win.calls, expected)
		}
	})
}
