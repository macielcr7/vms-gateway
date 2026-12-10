package camera

import "testing"

func TestErrCameraNotFound_IsNotNil(t *testing.T) {
	if ErrCameraNotFound == nil {
		t.Fatalf("expected non-nil error")
	}
}
