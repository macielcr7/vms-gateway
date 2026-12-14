package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
)

func (u Usecase) ListRecordings(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, filter recordingrepo.ListFilter) ([]recordingentity.Recording, pagination.Meta, error) {
	if !validMediaWindow(filter.CameraID, filter.From, filter.To) {
		return nil, pagination.Meta{}, interfaces.ErrInvalidArgument
	}
	if u.Recordings == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	return u.Recordings.ListRecordings(ctx, rctx, p, filter)
}
