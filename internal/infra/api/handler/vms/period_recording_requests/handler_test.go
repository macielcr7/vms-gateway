package periodrecordingrequests

import (
	"testing"

	period "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/period_recording_request"
)

func TestRequestStatusIsIndependentOfMedia(t *testing.T) {
	for _, tc := range []struct{ state, want string }{
		{"capture_failed", "capture_failed"}, {"available", "available"}, {"blocked", "blocked"},
		{"", "unknown"}, {"future_value", "unknown"},
	} {
		got := toOpenAPI(period.PeriodRecordingRequest{Status: "completed", ReplaySessionID: 12, MediaState: tc.state})
		if got.Status != "completed" || got.MediaState == nil || string(*got.MediaState) != tc.want {
			t.Fatalf("media %q: %+v", tc.state, got)
		}
	}
}
