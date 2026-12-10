package recording

import "testing"

func TestRecording_Zero(t *testing.T) {
	var r Recording
	if r.ID != 0 {
		t.Fatalf("expected zero")
	}
}
