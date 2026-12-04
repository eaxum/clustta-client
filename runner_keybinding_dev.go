//go:build !production

package main

import (
	"clustta/services"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const openRunnerPickerEvent = "open-runner-picker"

func registerRunnerKeyBinding(keyBindings map[string]func(application.Window), modifier string) {
	keyBindings[modifier+"+shift+r"] = func(window application.Window) {
		app.Event.Emit(openRunnerPickerEvent)
	}
}

func runnerServices() []application.Service {
	return []application.Service{application.NewService(&services.RunnerService{})}
}
