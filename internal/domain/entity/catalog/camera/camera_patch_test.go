package camera

import "testing"

func TestCameraPatch_Empty(t *testing.T) {
	var p CameraPatch
	if p.Name != nil {
		t.Fatalf("expected nil")
	}
}
