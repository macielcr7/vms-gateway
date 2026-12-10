package camera

import "testing"

func TestStreamType_String(t *testing.T) {
	if string(StreamTypeMain) == "" {
		t.Fatalf("expected non-empty")
	}
}
