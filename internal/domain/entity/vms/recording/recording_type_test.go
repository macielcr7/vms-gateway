package recording

import "testing"

func TestRecordingType_String(t *testing.T) {
	if string(RecordingTypeMotion) == "" {
		t.Fatalf("expected non-empty")
	}
}
