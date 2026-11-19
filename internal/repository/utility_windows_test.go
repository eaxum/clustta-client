//go:build windows

package repository

import (
	"clustta/internal/error_service"
	"errors"
	"testing"
)

func TestRestoreDestinationErrorClassifiesWindowsSharingViolation(t *testing.T) {
	err := restoreDestinationError("asset.blend", windowsErrorSharingViolation)
	if !errors.Is(err, error_service.ErrCheckpointFileInUse) {
		t.Fatalf("expected file-in-use error, got %v", err)
	}
}
