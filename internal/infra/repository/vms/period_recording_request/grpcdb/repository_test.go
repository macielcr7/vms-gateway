package grpcdb

import (
	"testing"

	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
)

func TestMapPeriodOutcomePreservesDispatch(t *testing.T) {
	item, err := mapEntity(&mediapb.PeriodRecording{
		Id: 4, ReplaySessionId: 12,
		Status:     mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_COMPLETED,
		MediaState: "capture_failed",
	})
	if err != nil || item.Status != "completed" || item.ReplaySessionID != 12 || item.MediaState != "capture_failed" {
		t.Fatal(item, err)
	}
}
