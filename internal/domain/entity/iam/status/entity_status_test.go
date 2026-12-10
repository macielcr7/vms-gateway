package status

import "testing"

func TestEntityStatus_String(t *testing.T) {
	if string(EntityStatusActive) == "" {
		t.Fatalf("expected non-empty")
	}
}
