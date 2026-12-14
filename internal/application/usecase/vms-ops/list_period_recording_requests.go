package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	periodrecordingrequestentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/period_recording_request"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	periodrecordingrequestrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/period_recording_request"
)

func (u Usecase) ListPeriodRecordingRequests(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, filter periodrecordingrequestrepo.ListFilter) ([]periodrecordingrequestentity.PeriodRecordingRequest, pagination.Meta, error) {
	if !validMediaWindow(filter.CameraID, filter.From, filter.To) {
		return nil, pagination.Meta{}, interfaces.ErrInvalidArgument
	}
	if u.PeriodRecordingRequests == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	return u.PeriodRecordingRequests.ListPeriodRecordingRequests(ctx, rctx, p, filter)
}
