package recording

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrRecordingNotFound_IsSentinel(t *testing.T) {
	if ErrRecordingNotFound == nil {
		t.Fatalf("expected error")
	}
	if ErrRecordingNotFound.Error() == "" {
		t.Fatalf("expected message")
	}

	wrapped := fmt.Errorf("wrap: %w", ErrRecordingNotFound)
	if !errors.Is(wrapped, ErrRecordingNotFound) {
		t.Fatalf("expected wrapped error to match sentinel")
	}
}
