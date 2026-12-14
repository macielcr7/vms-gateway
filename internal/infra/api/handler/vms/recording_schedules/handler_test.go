package recordingschedules

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	schedule "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
)

func TestScheduleListingDistinguishesMissingAndEmptyRuns(t *testing.T) {
	s := schedule.RecordingSchedule{ID: 7}
	legacy, err := json.Marshal(toOpenAPIListItem(s, true))
	if err != nil || strings.Contains(string(legacy), "runs") {
		t.Fatalf("legacy response %s err=%v", legacy, err)
	}
	s.Runs = []schedule.Run{}
	empty, err := json.Marshal(toOpenAPIListItem(s, true))
	if err != nil || !strings.Contains(string(empty), `"runs":[]`) || !strings.Contains(string(empty), `"runs_truncated":false`) {
		t.Fatalf("empty response %s err=%v", empty, err)
	}
}

func TestScheduleListingRequiresPermissionForRecordingIDs(t *testing.T) {
	s := schedule.RecordingSchedule{ID: 7, RunsTruncated: true, Runs: []schedule.Run{
		{ScheduledStart: time.Now(), RecordingID: 999, Outcome: "started"},
		{ScheduledStart: time.Now(), Outcome: "skipped", OutcomeReason: "occurrence_missed"},
		{ScheduledStart: time.Now()},
	}}
	for _, allowed := range []bool{true, false} {
		out := toOpenAPIListItem(s, allowed)
		runs := *out.Runs
		if len(runs) != 3 || !*out.RunsTruncated || (runs[0].RecordingId != nil) != allowed ||
			(allowed && *runs[0].RecordingId != 999) || *runs[1].OutcomeReason != "occurrence_missed" ||
			runs[2].Outcome != nil || runs[2].OutcomeReason != nil || runs[2].RecordingId != nil {
			t.Fatalf("allowed=%v, response=%+v", allowed, runs)
		}
	}
}
