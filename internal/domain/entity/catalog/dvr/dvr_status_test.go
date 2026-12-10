package dvr

import "testing"

func TestDvrStatus_String(t *testing.T) {
	if string(DvrStatusActive) == "" {
		t.Fatalf("expected non-empty")
	}
}
