package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	recordingschedulerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
)

func (u Usecase) ListRecordingSchedules(ctx context.Context, rctx requestcontext.RequestContext, filter recordingschedulerepo.ListFilter, p pagination.Pagination) ([]recordingscheduleentity.RecordingSchedule, pagination.Meta, error) {
	if !validMediaWindow(filter.CameraID, filter.From, filter.To) {
		return nil, pagination.Meta{}, interfaces.ErrInvalidArgument
	}
	if u.RecordingSchedules == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	items, meta, err := u.RecordingSchedules.ListRecordingSchedules(ctx, rctx, filter, p)
	if err != nil {
		return nil, pagination.Meta{}, err
	}

	items, err = u.resolveRecordingScheduleEffectivePolicies(ctx, rctx, items)
	if err != nil {
		return nil, pagination.Meta{}, err
	}
	return items, meta, nil
}
