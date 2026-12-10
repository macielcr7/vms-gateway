package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingpolicy "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
)

const recordingRetentionDaysKey = "recording.retention_days"

func (u Usecase) GetRecordingPolicy(ctx context.Context, rctx requestcontext.RequestContext) (recordingpolicy.Config, error) {
	if u.Configs == nil {
		return recordingpolicy.Config{}, interfaces.ErrUnavailable
	}

	value, err := u.Configs.GetValue(ctx, rctx, recordingRetentionDaysKey)
	if err != nil && err != interfaces.ErrNotFound {
		return recordingpolicy.Config{}, err
	}

	cfg, parseErr := recordingpolicy.FromStorage(value)
	if parseErr != nil {
		return recordingpolicy.Config{}, parseErr
	}
	return cfg, nil
}

func (u Usecase) UpdateRecordingPolicy(ctx context.Context, rctx requestcontext.RequestContext, input recordingpolicy.Config) (recordingpolicy.Config, error) {
	if u.Configs == nil {
		return recordingpolicy.Config{}, interfaces.ErrUnavailable
	}
	if err := input.Validate(); err != nil {
		return recordingpolicy.Config{}, interfaces.ErrInvalidArgument
	}

	value, err := u.Configs.SetValue(ctx, rctx, recordingRetentionDaysKey, input.StorageValue())
	if err != nil {
		return recordingpolicy.Config{}, err
	}

	cfg, parseErr := recordingpolicy.FromStorage(value)
	if parseErr != nil {
		return recordingpolicy.Config{}, parseErr
	}
	u.recordVMSAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       rctx.UserID,
		Action:       auditActionRecordingPolicyUpdated,
		ResourceType: "recording_policy",
		ResourceID:   1,
		DetailsJSON: mustMarshalVMSAuditDetails(map[string]any{
			"retention_days": cfg.RetentionDays,
		}),
		IPAddress: rctx.IP,
		UserAgent: rctx.UserAgent,
	})
	return cfg, nil
}
