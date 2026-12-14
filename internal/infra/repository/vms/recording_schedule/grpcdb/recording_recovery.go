package grpcdb

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingrecoveryrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_recovery"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
)

func (r *Repository) GetRecordingRecovery(ctx context.Context, rctx requestcontext.RequestContext, scope recordingrecoveryrepo.Scope, targetID uint64) (recordingrecoveryrepo.Report, error) {
	resp, err := r.client.Media.GetRecordingRecovery(ctx, &mediapb.GetRecordingRecoveryRequest{
		Context:  grpcdbshared.ToCommonRequestContext(rctx),
		Scope:    string(scope),
		TargetId: targetID,
	})
	if err != nil {
		return recordingrecoveryrepo.Report{}, grpcdbshared.MapGRPCError(err)
	}
	if resp == nil || resp.GetReport() == nil {
		return recordingrecoveryrepo.Report{}, interfaces.ErrUnavailable
	}
	return mapRecordingRecoveryReport(resp.GetReport()), nil
}

func (r *Repository) SetRecordingRecovery(ctx context.Context, rctx requestcontext.RequestContext, params recordingrecoveryrepo.UpdateParams) (recordingrecoveryrepo.Report, error) {
	resp, err := r.client.Media.SetRecordingRecovery(ctx, &mediapb.SetRecordingRecoveryRequest{
		Context:       grpcdbshared.ToCommonRequestContext(rctx),
		Scope:         string(params.Scope),
		TargetId:      params.TargetID,
		CondominiumId: params.CondominiumID,
		DvrId:         params.DVRID,
		Mode:          string(params.Mode),
		MaxSeconds:    params.MaxSeconds,
		Revision:      params.Revision,
	})
	if err != nil {
		return recordingrecoveryrepo.Report{}, grpcdbshared.MapGRPCError(err)
	}
	if resp == nil || resp.GetReport() == nil {
		return recordingrecoveryrepo.Report{}, interfaces.ErrUnavailable
	}
	return mapRecordingRecoveryReport(resp.GetReport()), nil
}

func mapRecordingRecoveryReport(report *mediapb.RecordingRecoveryResponse) recordingrecoveryrepo.Report {
	return recordingrecoveryrepo.Report{
		Scope:               recordingrecoveryrepo.Scope(report.GetScope()),
		TargetID:            report.GetTargetId(),
		TargetName:          report.GetTargetName(),
		CondominiumID:       report.GetCondominiumId(),
		DVRID:               report.GetDvrId(),
		Mode:                recordingrecoveryrepo.Mode(report.GetMode()),
		MaxSeconds:          report.GetMaxSeconds(),
		Revision:            report.GetRevision(),
		EffectiveMode:       recordingrecoveryrepo.Mode(report.GetEffectiveMode()),
		EffectiveSource:     recordingrecoveryrepo.EffectiveSource(report.GetEffectiveSource()),
		EffectiveMaxSeconds: report.GetEffectiveMaxSeconds(),
		RuntimeKnown:        report.GetRuntimeKnown(),
		SchedulerLimit:      report.GetSchedulerLimit(),
		SchedulerMaxSeconds: report.GetSchedulerMaxSeconds(),
		Restricted:          report.GetRestricted(),
		Allowed:             report.GetAllowed(),
		ConversionEnabled:   report.GetConversionEnabled(),
		Queued:              report.GetQueued(),
		Running:             report.GetRunning(),
		Attempts24h:         report.GetAttempts_24H(),
		Recovered24h:        report.GetRecovered_24H(),
		Failed24h:           report.GetFailed_24H(),
		AvgSeconds24h:       report.GetAvgSeconds_24H(),
		Available:           report.GetAvailable(),
		CapacityVisible:     report.GetCapacityVisible(), DVRBusy: report.DvrBusy, RecoveryBlocked: report.RecoveryBlocked,
		StorageState: report.StorageState, StorageObservedAt: recoveryTime(report.StorageObservedAt),
		LastConclusiveState: report.LastConclusiveState, LastConclusiveObservedAt: recoveryTime(report.LastConclusiveObservedAt),
	}
}
