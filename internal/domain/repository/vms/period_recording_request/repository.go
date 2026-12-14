package periodrecordingrequest

import (
	"context"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	periodrecordingrequestentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/period_recording_request"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type ListFilter struct {
	From, To *time.Time
	DvrID    uint64
	CameraID uint64
	UserID   uint64
	Status   string
	Query    string
}

type Repository interface {
	ListPeriodRecordingRequests(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, filter ListFilter) ([]periodrecordingrequestentity.PeriodRecordingRequest, pagination.Meta, error)
	CreatePeriodRecordingRequest(ctx context.Context, rctx requestcontext.RequestContext, dvrID, cameraID, userID uint64, start, end, releaseAt time.Time, assisted bool) (periodrecordingrequestentity.PeriodRecordingRequest, error)
	GetPeriodRecordingRequest(ctx context.Context, rctx requestcontext.RequestContext, requestID uint64) (periodrecordingrequestentity.PeriodRecordingRequest, error)
}
