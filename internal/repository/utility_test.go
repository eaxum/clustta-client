package repository

import (
	"clustta/internal/error_service"
	"errors"
	"io/fs"
	"testing"
)

func TestRestoreDestinationErrorClassifiesPermissionFailure(t *testing.T) {
	err := restoreDestinationError("asset.blend", fs.ErrPermission)
	if !errors.Is(err, error_service.ErrCheckpointFilePermissionDenied) {
		t.Fatalf("expected permission error, got %v", err)
	}
}

func TestRestoreDestinationErrorClassifiesUnknownFailure(t *testing.T) {
	err := restoreDestinationError("asset.blend", errors.New("unexpected failure"))
	if !errors.Is(err, error_service.ErrCheckpointFileReplaceFailed) {
		t.Fatalf("expected replacement error, got %v", err)
	}
}
