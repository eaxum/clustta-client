package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestSaveSettingsFileConcurrentReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "account.json")
	long := strings.Repeat("theme", 2000)
	if err := saveSettingsFile(path, Settings{Theme: long}); err != nil {
		t.Fatal(err)
	}
	var writers sync.WaitGroup
	for _, theme := range []string{"light", long} {
		writers.Add(1)
		go func(theme string) {
			defer writers.Done()
			for range 10 {
				settingsFileMu.Lock()
				err := saveSettingsFile(path, Settings{Theme: theme})
				settingsFileMu.Unlock()
				if err != nil {
					t.Error(err)
					return
				}
				data, err := os.ReadFile(path)
				if err != nil || !json.Valid(data) {
					t.Errorf("settings file contains incomplete JSON: %v", err)
					return
				}
			}
		}(theme)
	}
	writers.Wait()
	if err := saveSettingsFile(path, Settings{Theme: "light"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var settings Settings
	if err = json.Unmarshal(data, &settings); err != nil || settings.Theme != "light" {
		t.Fatalf("shorter settings did not replace the old JSON: %v", err)
	}
}
