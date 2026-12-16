package services

import (
	"errors"
	"fmt"
	"testing"
)

func TestIsPushFailureReported(t *testing.T) {
	reported := &pushReportedError{err: errors.New("1 asset(s) failed to push")}
	if !IsPushFailureReported(reported) || !IsPushFailureReported(fmt.Errorf("wrapped: %w", reported)) {
		t.Fatal("expected reported error to be detected")
	}
	if IsPushFailureReported(errors.New("token invalid")) || IsPushFailureReported(nil) {
		t.Fatal("unreported errors must not be detected")
	}
}
