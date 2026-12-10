package alert

import "testing"

func TestSeverityIsValid(t *testing.T) {
	valid := []Severity{SeverityLow, SeverityMedium, SeverityHigh, SeverityCritical}
	for _, item := range valid {
		if !item.IsValid() {
			t.Fatalf("expected %q to be valid", item)
		}
	}
	if Severity("wat").IsValid() {
		t.Fatalf("expected invalid severity")
	}
}
