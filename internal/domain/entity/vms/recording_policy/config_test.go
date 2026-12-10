package recordingpolicy

import "testing"

func TestFromStorage_DefaultsWhenEmpty(t *testing.T) {
	got, err := FromStorage("")
	if err != nil {
		t.Fatalf("FromStorage error: %v", err)
	}
	if got.RetentionDays != DefaultRetentionDays {
		t.Fatalf("RetentionDays=%d want %d", got.RetentionDays, DefaultRetentionDays)
	}
}

func TestFromStorage_RejectsOutOfRangeValue(t *testing.T) {
	if _, err := FromStorage("0"); err == nil {
		t.Fatal("expected range validation error")
	}
}

func TestConfig_StorageValue(t *testing.T) {
	if got := (Config{RetentionDays: 90}).StorageValue(); got != "90" {
		t.Fatalf("StorageValue=%q want %q", got, "90")
	}
}
