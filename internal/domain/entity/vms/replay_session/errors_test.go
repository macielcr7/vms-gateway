package replaysession

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrReplaySessionNotFound_IsSentinel(t *testing.T) {
	if ErrReplaySessionNotFound == nil {
		t.Fatalf("expected error")
	}
	if ErrReplaySessionNotFound.Error() == "" {
		t.Fatalf("expected message")
	}

	wrapped := fmt.Errorf("wrap: %w", ErrReplaySessionNotFound)
	if !errors.Is(wrapped, ErrReplaySessionNotFound) {
		t.Fatalf("expected wrapped error to match sentinel")
	}
}
