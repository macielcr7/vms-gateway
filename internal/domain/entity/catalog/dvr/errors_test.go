package dvr

import "testing"

func TestErrDvrNotFound_IsNotNil(t *testing.T) {
	if ErrDvrNotFound == nil {
		t.Fatalf("expected non-nil error")
	}
}
