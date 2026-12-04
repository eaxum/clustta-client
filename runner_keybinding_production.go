//go:build production

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func registerRunnerKeyBinding(keyBindings map[string]func(application.Window), modifier string) {
}

func runnerServices() []application.Service {
	return nil
}
