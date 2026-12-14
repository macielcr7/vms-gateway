package shared

import (
	"net/url"
	"testing"
)

func TestMediaWindowQueryRequiresExplicitTimeZone(t *testing.T) {
	if err := ValidateMediaWindowQuery(nil); err != nil {
		t.Fatalf("legacy request: %v", err)
	}
	q := url.Values{"from": {"2026-06-12T09:00:00.001-03:00"}, "to": {"2026-06-12T13:00:00Z"}}
	if err := ValidateMediaWindowQuery(q); err != nil {
		t.Fatalf("valid interval: %v", err)
	}
	for _, key := range []string{"from", "to"} {
		for _, raw := range []string{"", "2026-06-12", "2026-06-12T00:00:00", "2026-06-12T00:00:00+24:00", "2026-06-12T00:00:00-03:60"} {
			if err := ValidateMediaWindowQuery(url.Values{key: {raw}}); err == nil || err.Status != 400 {
				t.Fatalf("unexpected acceptance of %s=%q", key, raw)
			}
		}
		if err := ValidateMediaWindowQuery(url.Values{key: {q.Get("from"), q.Get("to")}}); err == nil {
			t.Fatalf("duplicate %s accepted", key)
		}
	}
}
