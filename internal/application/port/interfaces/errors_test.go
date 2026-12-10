package interfaces

import "testing"

func TestErrors_AreNotNil(t *testing.T) {
	if ErrNotFound == nil {
		t.Fatalf("expected error")
	}
}
