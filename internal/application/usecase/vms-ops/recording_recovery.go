package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	recordingrecoveryrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_recovery"
)

const maxRecordingRecoverySeconds = 3600

func (u Usecase) GetRecordingRecovery(ctx context.Context, rctx requestcontext.RequestContext, scope recordingrecoveryrepo.Scope, targetID uint64) (recordingrecoveryrepo.Report, error) {
	if !validRecordingRecoveryTarget(scope, targetID) {
		return recordingrecoveryrepo.Report{}, interfaces.ErrInvalidArgument
	}
	if scope == recordingrecoveryrepo.ScopeCondominium && rctx.CondominiumID != 0 && targetID != rctx.CondominiumID {
		return recordingrecoveryrepo.Report{}, interfaces.ErrForbidden
	}
	if u.RecordingRecovery == nil {
		return recordingrecoveryrepo.Report{}, interfaces.ErrUnavailable
	}

	report, err := u.RecordingRecovery.GetRecordingRecovery(ctx, rctx, scope, targetID)
	if err != nil {
		return recordingrecoveryrepo.Report{}, err
	}
	if !validRecordingRecoveryReport(report, scope, targetID) {
		return recordingrecoveryrepo.Report{}, interfaces.ErrUnavailable
	}
	if rctx.CondominiumID != 0 {
		if scope == recordingrecoveryrepo.ScopeGlobal {
			if report.CondominiumID != rctx.CondominiumID {
				return recordingrecoveryrepo.Report{}, interfaces.ErrUnavailable
			}
		} else if report.CondominiumID != rctx.CondominiumID {
			return recordingrecoveryrepo.Report{}, interfaces.ErrForbidden
		}
		redactRecordingRecoveryCapacity(&report)
	}
	return report, nil
}

func (u Usecase) UpdateRecordingRecovery(ctx context.Context, rctx requestcontext.RequestContext, params recordingrecoveryrepo.UpdateParams) (recordingrecoveryrepo.Report, error) {
	if rctx.UserID == 0 {
		return recordingrecoveryrepo.Report{}, interfaces.ErrForbidden
	}
	if !validRecordingRecoveryUpdate(params) {
		return recordingrecoveryrepo.Report{}, interfaces.ErrInvalidArgument
	}
	if rctx.CondominiumID != 0 && params.CondominiumID != rctx.CondominiumID {
		return recordingrecoveryrepo.Report{}, interfaces.ErrForbidden
	}
	if u.RecordingRecovery == nil {
		return recordingrecoveryrepo.Report{}, interfaces.ErrUnavailable
	}

	report, err := u.RecordingRecovery.SetRecordingRecovery(ctx, rctx, params)
	if err != nil {
		return recordingrecoveryrepo.Report{}, err
	}
	if !validRecordingRecoveryReport(report, params.Scope, params.TargetID) ||
		report.CondominiumID != params.CondominiumID || report.DVRID != params.DVRID ||
		report.Mode != params.Mode || report.MaxSeconds != params.MaxSeconds || report.Revision <= params.Revision {
		return recordingrecoveryrepo.Report{}, interfaces.ErrUnavailable
	}
	if rctx.CondominiumID != 0 {
		if report.CondominiumID != rctx.CondominiumID {
			return recordingrecoveryrepo.Report{}, interfaces.ErrForbidden
		}
		redactRecordingRecoveryCapacity(&report)
	}
	u.recordVMSAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       rctx.UserID,
		Action:       auditActionRecordingRecoveryUpdated,
		ResourceType: "recording_recovery",
		ResourceID:   params.TargetID,
		DetailsJSON: mustMarshalVMSAuditDetails(map[string]any{
			"scope":          params.Scope,
			"target_id":      params.TargetID,
			"condominium_id": params.CondominiumID,
			"dvr_id":         params.DVRID,
			"mode":           params.Mode,
			"max_seconds":    params.MaxSeconds,
			"revision":       report.Revision,
		}),
		IPAddress: rctx.IP,
		UserAgent: rctx.UserAgent,
	})
	return report, nil
}

func redactRecordingRecoveryCapacity(report *recordingrecoveryrepo.Report) {
	report.CapacityVisible = false
	report.SchedulerLimit = 0
	report.Available = 0
}

func validRecordingRecoveryTarget(scope recordingrecoveryrepo.Scope, targetID uint64) bool {
	switch scope {
	case recordingrecoveryrepo.ScopeGlobal:
		return targetID == 0
	case recordingrecoveryrepo.ScopeCondominium, recordingrecoveryrepo.ScopeDVR, recordingrecoveryrepo.ScopeCamera:
		return targetID > 0
	default:
		return false
	}
}

func validRecordingRecoveryUpdate(params recordingrecoveryrepo.UpdateParams) bool {
	if params.Scope == recordingrecoveryrepo.ScopeGlobal || params.TargetID == 0 {
		return false
	}
	if !validRecordingRecoveryTarget(params.Scope, params.TargetID) {
		return false
	}
	switch params.Mode {
	case recordingrecoveryrepo.ModeInherit, recordingrecoveryrepo.ModeDisabled:
		if params.MaxSeconds != 0 {
			return false
		}
	case recordingrecoveryrepo.ModeEnabled:
		if params.MaxSeconds == 0 || params.MaxSeconds > maxRecordingRecoverySeconds {
			return false
		}
	default:
		return false
	}
	switch params.Scope {
	case recordingrecoveryrepo.ScopeCondominium:
		return params.CondominiumID == params.TargetID && params.DVRID == 0
	case recordingrecoveryrepo.ScopeDVR:
		return params.DVRID == params.TargetID
	case recordingrecoveryrepo.ScopeCamera:
		return params.DVRID > 0
	default:
		return false
	}
}

func validRecordingRecoveryReport(report recordingrecoveryrepo.Report, scope recordingrecoveryrepo.Scope, targetID uint64) bool {
	if report.Scope != scope || report.TargetID != targetID {
		return false
	}
	if targetID > 0 && targetID > uint64(1<<63-1) {
		return false
	}
	if report.CondominiumID > uint64(1<<63-1) || report.DVRID > uint64(1<<63-1) || report.Revision > uint64(1<<63-1) {
		return false
	}
	switch report.Mode {
	case recordingrecoveryrepo.ModeInherit, recordingrecoveryrepo.ModeEnabled, recordingrecoveryrepo.ModeDisabled:
	default:
		return false
	}
	if report.Mode == recordingrecoveryrepo.ModeEnabled {
		if report.MaxSeconds == 0 || report.MaxSeconds > maxRecordingRecoverySeconds {
			return false
		}
	} else if report.MaxSeconds != 0 {
		return false
	}
	switch report.EffectiveMode {
	case recordingrecoveryrepo.ModeEnabled, recordingrecoveryrepo.ModeDisabled:
	default:
		return false
	}
	switch report.EffectiveSource {
	case recordingrecoveryrepo.EffectiveSourceScheduler,
		recordingrecoveryrepo.EffectiveSourceCondominium,
		recordingrecoveryrepo.EffectiveSourceDVR,
		recordingrecoveryrepo.EffectiveSourceCamera:
	default:
		return false
	}
	switch scope {
	case recordingrecoveryrepo.ScopeGlobal:
		return targetID == 0
	case recordingrecoveryrepo.ScopeCondominium:
		return report.CondominiumID == targetID && report.DVRID == 0
	case recordingrecoveryrepo.ScopeDVR:
		return report.DVRID == targetID
	case recordingrecoveryrepo.ScopeCamera:
		return report.DVRID > 0
	default:
		return false
	}
}
