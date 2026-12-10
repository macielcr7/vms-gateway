package user

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrUserNotFound_IsSentinel(t *testing.T) {
	if ErrUserNotFound == nil {
		t.Fatalf("expected error")
	}
	if ErrUserNotFound.Error() == "" {
		t.Fatalf("expected message")
	}

	wrapped := fmt.Errorf("wrap: %w", ErrUserNotFound)
	if !errors.Is(wrapped, ErrUserNotFound) {
		t.Fatalf("expected wrapped error to match sentinel")
	}
}
