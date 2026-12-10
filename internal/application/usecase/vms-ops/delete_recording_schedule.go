package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bindingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy_binding"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	recordingschedulerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
)

func (u Usecase) DeleteRecordingSchedule(ctx context.Context, rctx requestcontext.RequestContext, scheduleID uint64) (bool, error) {
	if u.RecordingSchedules == nil {
		return false, interfaces.ErrUnavailable
	}
	if scheduleID == 0 {
		return false, interfaces.ErrInvalidArgument
	}
	items, _, err := u.RecordingSchedules.ListRecordingSchedules(ctx, rctx, recordingschedulerepo.ListFilter{
		ScheduleID: scheduleID,
	}, pagination.Pagination{
		Page:    1,
		PerPage: 1,
		Sort:    "updated_at",
		Order:   "desc",
	})
	if err != nil {
		return false, err
	}
	if len(items) == 0 {
		return false, nil
	}

	deleted, err := u.RecordingSchedules.DeleteRecordingSchedule(ctx, rctx, scheduleID)
	if err != nil || !deleted {
		return deleted, err
	}
	if u.RecordingPolicyBindings != nil {
		if _, err := u.RecordingPolicyBindings.DeleteRecordingPolicyBinding(ctx, rctx, bindingentity.ScopeSchedule, scheduleID); err != nil {
			return false, err
		}
	}
	if err := u.reconcileRecordingScheduleCameraBinding(ctx, rctx, items[0].CameraID); err != nil {
		return false, err
	}
	return true, nil
}
