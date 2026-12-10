package permission

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrPermissionNotFound_IsSentinel(t *testing.T) {
	if ErrPermissionNotFound == nil {
		t.Fatalf("expected error")
	}
	if ErrPermissionNotFound.Error() == "" {
		t.Fatalf("expected message")
	}

	wrapped := fmt.Errorf("wrap: %w", ErrPermissionNotFound)
	if !errors.Is(wrapped, ErrPermissionNotFound) {
		t.Fatalf("expected wrapped error to match sentinel")
	}
}
