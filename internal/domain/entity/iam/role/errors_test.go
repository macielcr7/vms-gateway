package role

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrRoleNotFound_IsSentinel(t *testing.T) {
	if ErrRoleNotFound == nil {
		t.Fatalf("expected error")
	}
	if ErrRoleNotFound.Error() == "" {
		t.Fatalf("expected message")
	}

	wrapped := fmt.Errorf("wrap: %w", ErrRoleNotFound)
	if !errors.Is(wrapped, ErrRoleNotFound) {
		t.Fatalf("expected wrapped error to match sentinel")
	}
}
