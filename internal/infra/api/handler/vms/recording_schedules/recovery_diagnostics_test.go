package recordingschedules

import (
	"encoding/json"
	"testing"
	"time"

	recovery "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_recovery"
	schedule "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
)

func TestRecoveryDiagnosticsDistinguishMissingDecisionFromReleased(t *testing.T) {
	legacy, err := json.Marshal(toOpenAPIRecovery(recovery.Report{}))
	var fields map[string]any
	if err != nil || json.Unmarshal(legacy, &fields) != nil {
		t.Fatal("invalid recovery report")
	}
	for _, key := range []string{"storage_state", "dvr_busy", "last_conclusive_state", "recovery_blocked"} {
		if _, ok := fields[key]; ok {
			t.Errorf("legacy response gained %s", key)
		}
	}
	blocked, busy := true, false
	at := time.Date(2026, 12, 14, 15, 30, 0, 0, time.UTC)
	row := toOpenAPIRecovery(recovery.Report{StorageState: "unknown", LastConclusiveState: "missing", LastConclusiveObservedAt: &at, RecoveryBlocked: &blocked, DVRBusy: &busy})
	if row.RecoveryBlocked == nil || !*row.RecoveryBlocked || row.DvrBusy == nil || *row.DvrBusy || row.LastConclusiveState == nil || *row.LastConclusiveState != "missing" || row.LastConclusiveObservedAt != &at {
		t.Fatalf("lost storage veto: %+v", row)
	}
	next := at.Add(time.Minute)
	report := coverageResponse(schedule.CoverageReport{Items: []schedule.Observation{
		{RecoveryReason: "storage_unavailable", RecoveryCheckedAt: &at, RecoveryNextAt: &next}, {},
	}})
	a, b := report.Items[0], report.Items[1]
	if a.RecoveryReason == nil || *a.RecoveryReason != "storage_unavailable" || a.RecoveryCheckedAt != &at || a.RecoveryNextAt != &next || b.RecoveryReason != nil || b.RecoveryNextAt != nil {
		t.Fatal("decision leaked or lost", report)
	}
}
