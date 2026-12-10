package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
	recordingschedulerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
)

func (u Usecase) UpdateRecordingSchedule(ctx context.Context, rctx requestcontext.RequestContext, scheduleID uint64, params recordingschedulerepo.Params) (recordingscheduleentity.RecordingSchedule, error) {
	if u.RecordingSchedules == nil || u.Cameras == nil {
		return recordingscheduleentity.RecordingSchedule{}, interfaces.ErrUnavailable
	}
	if scheduleID == 0 {
		return recordingscheduleentity.RecordingSchedule{}, interfaces.ErrInvalidArgument
	}
	if err := validateRecordingScheduleCatalog(ctx, rctx, u.Cameras, params.DvrID, params.CameraID); err != nil {
		return recordingscheduleentity.RecordingSchedule{}, err
	}
	originalProfileID := params.ProfileID
	originalRetentionDays := params.RetentionDays
	params.UserID = rctx.UserID
	params.ProfileID = 0
	params.RetentionDays = scheduleRetentionDaysForWrite(originalProfileID, params.RetentionDays)

	item, err := u.RecordingSchedules.UpdateRecordingSchedule(ctx, rctx, scheduleID, params)
	if err != nil {
		return recordingscheduleentity.RecordingSchedule{}, err
	}
	if originalProfileID == 0 {
		item.RetentionDays = originalRetentionDays
	}
	if err := u.syncRecordingScheduleCameraBindingForWrite(ctx, rctx, item.CameraID, originalProfileID, originalRetentionDays); err != nil {
		return recordingscheduleentity.RecordingSchedule{}, err
	}
	if err := u.syncRecordingScheduleBindingForWrite(ctx, rctx, item.ID, originalProfileID, originalRetentionDays); err != nil {
		return recordingscheduleentity.RecordingSchedule{}, err
	}

	items, err := u.resolveRecordingScheduleEffectivePolicies(ctx, rctx, []recordingscheduleentity.RecordingSchedule{item})
	if err != nil {
		return recordingscheduleentity.RecordingSchedule{}, err
	}
	return items[0], nil
}
