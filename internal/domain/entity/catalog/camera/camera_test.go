package camera

import "testing"

func TestNewCamera_RequiresDvrID(t *testing.T) {
	_, err := NewCamera(0, "Cam")
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestNewCamera_RequiresNonWhitespaceName(t *testing.T) {
	_, err := NewCamera(1, "   ")
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestNewCamera_Ok(t *testing.T) {
	c, err := NewCamera(1, "Cam")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Status != CameraStatusActive {
		t.Fatalf("expected default status active")
	}
}
