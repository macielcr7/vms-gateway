package vmsops

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingrecoveryrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_recovery"
)

type recordingRecoveryRepoSpy struct {
	getReport recordingrecoveryrepo.Report
	setReport recordingrecoveryrepo.Report
	getErr    error
	setErr    error
	getScope  recordingrecoveryrepo.Scope
	getTarget uint64
	setParams recordingrecoveryrepo.UpdateParams
	getCalls  int
	setCalls  int
}

func (r *recordingRecoveryRepoSpy) GetRecordingRecovery(_ context.Context, _ requestcontext.RequestContext, scope recordingrecoveryrepo.Scope, targetID uint64) (recordingrecoveryrepo.Report, error) {
	r.getCalls++
	r.getScope, r.getTarget = scope, targetID
	return r.getReport, r.getErr
}

func (r *recordingRecoveryRepoSpy) SetRecordingRecovery(_ context.Context, _ requestcontext.RequestContext, params recordingrecoveryrepo.UpdateParams) (recordingrecoveryrepo.Report, error) {
	r.setCalls++
	r.setParams = params
	return r.setReport, r.setErr
}

func validRecoveryReport(scope recordingrecoveryrepo.Scope, targetID, condominiumID, dvrID uint64) recordingrecoveryrepo.Report {
	return recordingrecoveryrepo.Report{
		Scope:               scope,
		TargetID:            targetID,
		TargetName:          "Target",
		CondominiumID:       condominiumID,
		DVRID:               dvrID,
		Mode:                recordingrecoveryrepo.ModeInherit,
		Revision:            2,
		EffectiveMode:       recordingrecoveryrepo.ModeEnabled,
		EffectiveSource:     recordingrecoveryrepo.EffectiveSourceScheduler,
		EffectiveMaxSeconds: 600,
		RuntimeKnown:        true,
		SchedulerLimit:      12,
		SchedulerMaxSeconds: 3600,
		Allowed:             true,
		ConversionEnabled:   true,
		Queued:              3,
		Running:             1,
		Attempts24h:         9,
		Recovered24h:        6,
		Failed24h:           3,
		AvgSeconds24h:       12,
		Available:           11,
		CapacityVisible:     true,
	}
}

func TestGetRecordingRecoveryRedactsCapacityForScopedUsers(t *testing.T) {
	for _, tc := range []struct {
		name   string
		scope  recordingrecoveryrepo.Scope
		target uint64
		dvrID  uint64
	}{
		{name: "global", scope: recordingrecoveryrepo.ScopeGlobal},
		{name: "condominium", scope: recordingrecoveryrepo.ScopeCondominium, target: 12},
		{name: "dvr", scope: recordingrecoveryrepo.ScopeDVR, target: 7, dvrID: 7},
		{name: "camera", scope: recordingrecoveryrepo.ScopeCamera, target: 35, dvrID: 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &recordingRecoveryRepoSpy{getReport: validRecoveryReport(tc.scope, tc.target, 12, tc.dvrID)}
			uc := Usecase{RecordingRecovery: repo}
			got, err := uc.GetRecordingRecovery(context.Background(), requestcontext.RequestContext{CondominiumID: 12}, tc.scope, tc.target)
			if err != nil {
				t.Fatalf("GetRecordingRecovery error: %v", err)
			}
			if got.CapacityVisible || got.SchedulerLimit != 0 || got.Available != 0 {
				t.Fatalf("capacity was not redacted: %+v", got)
			}
			if got.Queued != 3 || got.Attempts24h != 9 {
				t.Fatalf("operational indicators were lost: %+v", got)
			}
		})
	}
}

func TestGetRecordingRecoveryRejectsCrossCondominiumAndInvalidReports(t *testing.T) {
	userContext := requestcontext.RequestContext{CondominiumID: 12}
	otherCondominium := &recordingRecoveryRepoSpy{getReport: validRecoveryReport(recordingrecoveryrepo.ScopeCondominium, 13, 13, 0)}
	if _, err := (Usecase{RecordingRecovery: otherCondominium}).GetRecordingRecovery(context.Background(), userContext, recordingrecoveryrepo.ScopeCondominium, 13); !errors.Is(err, interfaces.ErrForbidden) {
		t.Fatalf("cross-condominium read error=%v", err)
	}

	badReport := validRecoveryReport(recordingrecoveryrepo.ScopeDVR, 7, 12, 8)
	badRepo := &recordingRecoveryRepoSpy{getReport: badReport}
	if _, err := (Usecase{RecordingRecovery: badRepo}).GetRecordingRecovery(context.Background(), userContext, recordingrecoveryrepo.ScopeDVR, 7); !errors.Is(err, interfaces.ErrUnavailable) {
		t.Fatalf("invalid report error=%v", err)
	}
	if _, err := (Usecase{}).GetRecordingRecovery(context.Background(), requestcontext.RequestContext{}, recordingrecoveryrepo.ScopeGlobal, 1); !errors.Is(err, interfaces.ErrInvalidArgument) {
		t.Fatalf("global target error=%v", err)
	}
}

func TestUpdateRecordingRecoveryChecksScopeAndAuditsChanges(t *testing.T) {
	params := recordingrecoveryrepo.UpdateParams{
		Scope:         recordingrecoveryrepo.ScopeCamera,
		TargetID:      35,
		CondominiumID: 12,
		DVRID:         7,
		Mode:          recordingrecoveryrepo.ModeEnabled,
		MaxSeconds:    900,
		Revision:      2,
	}
	report := validRecoveryReport(params.Scope, params.TargetID, params.CondominiumID, params.DVRID)
	report.Mode, report.MaxSeconds, report.Revision = params.Mode, params.MaxSeconds, 3
	repo := &recordingRecoveryRepoSpy{setReport: report}
	logs := &activityLogRepoSpy{}
	uc := Usecase{RecordingRecovery: repo, ActivityLogs: logs}
	rctx := requestcontext.RequestContext{UserID: 33, CondominiumID: 12, IP: "192.0.2.5", UserAgent: "test"}

	got, err := uc.UpdateRecordingRecovery(context.Background(), rctx, params)
	if err != nil {
		t.Fatalf("UpdateRecordingRecovery error: %v", err)
	}
	if got.CapacityVisible || got.SchedulerLimit != 0 || got.Available != 0 {
		t.Fatalf("scoped update exposed capacity: %+v", got)
	}
	if repo.setCalls != 1 || repo.setParams != params {
		t.Fatalf("set params=%+v calls=%d", repo.setParams, repo.setCalls)
	}
	if len(logs.inputs) != 1 || logs.inputs[0].Action != auditActionRecordingRecoveryUpdated || logs.inputs[0].ResourceID != params.TargetID {
		t.Fatalf("audit inputs=%+v", logs.inputs)
	}
	var details map[string]any
	if err := json.Unmarshal([]byte(logs.inputs[0].DetailsJSON), &details); err != nil {
		t.Fatalf("invalid audit details: %v", err)
	}
	if details["scope"] != string(params.Scope) || details["revision"] != float64(3) || details["max_seconds"] != float64(900) {
		t.Fatalf("audit details=%+v", details)
	}
}

func TestUpdateRecordingRecoveryRejectsInvalidOrUnscopedChanges(t *testing.T) {
	valid := recordingrecoveryrepo.UpdateParams{
		Scope:         recordingrecoveryrepo.ScopeDVR,
		TargetID:      7,
		CondominiumID: 12,
		DVRID:         7,
		Mode:          recordingrecoveryrepo.ModeDisabled,
	}
	for _, tc := range []struct {
		name  string
		ctx   requestcontext.RequestContext
		input recordingrecoveryrepo.UpdateParams
		want  error
	}{
		{name: "anonymous user", ctx: requestcontext.RequestContext{CondominiumID: 12}, input: valid, want: interfaces.ErrForbidden},
		{name: "cross condominium", ctx: requestcontext.RequestContext{UserID: 2, CondominiumID: 13}, input: valid, want: interfaces.ErrForbidden},
		{name: "global is read only", ctx: requestcontext.RequestContext{UserID: 2}, input: recordingrecoveryrepo.UpdateParams{Scope: recordingrecoveryrepo.ScopeGlobal}, want: interfaces.ErrInvalidArgument},
		{name: "invalid mode seconds", ctx: requestcontext.RequestContext{UserID: 2}, input: func() recordingrecoveryrepo.UpdateParams {
			p := valid
			p.Mode, p.MaxSeconds = recordingrecoveryrepo.ModeDisabled, 1
			return p
		}(), want: interfaces.ErrInvalidArgument},
		{name: "enabled limit too high", ctx: requestcontext.RequestContext{UserID: 2}, input: func() recordingrecoveryrepo.UpdateParams {
			p := valid
			p.Mode, p.MaxSeconds = recordingrecoveryrepo.ModeEnabled, 3601
			return p
		}(), want: interfaces.ErrInvalidArgument},
		{name: "condominium dvr relationship", ctx: requestcontext.RequestContext{UserID: 2}, input: recordingrecoveryrepo.UpdateParams{Scope: recordingrecoveryrepo.ScopeCondominium, TargetID: 12, CondominiumID: 12, DVRID: 7, Mode: recordingrecoveryrepo.ModeInherit}, want: interfaces.ErrInvalidArgument},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := (Usecase{RecordingRecovery: &recordingRecoveryRepoSpy{}}).UpdateRecordingRecovery(context.Background(), tc.ctx, tc.input)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error=%v want %v", err, tc.want)
			}
		})
	}
}
