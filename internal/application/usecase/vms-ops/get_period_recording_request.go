package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	periodrecordingrequestentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/period_recording_request"
)

func (u Usecase) GetPeriodRecordingRequest(ctx context.Context, rctx requestcontext.RequestContext, requestID uint64) (periodrecordingrequestentity.PeriodRecordingRequest, error) {
	if u.PeriodRecordingRequests == nil {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, interfaces.ErrUnavailable
	}
	if requestID == 0 {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, interfaces.ErrInvalidArgument
	}
	return u.PeriodRecordingRequests.GetPeriodRecordingRequest(ctx, rctx, requestID)
}
