package camera

import "testing"

func TestCameraStatus_String(t *testing.T) {
	if string(CameraStatusActive) == "" {
		t.Fatalf("expected non-empty")
	}
}
