//go:build !windows

package services

import "errors"

func captureMainWindowPNG() ([]byte, error) {
	return nil, errors.New("runner screenshot capture is only implemented on Windows")
}
