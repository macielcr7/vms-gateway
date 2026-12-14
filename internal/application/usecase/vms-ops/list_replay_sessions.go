package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	replaysessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	replaysessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
)

func (u Usecase) ListReplaySessions(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, filter replaysessionrepo.ListFilter) ([]replaysessionentity.ReplaySession, pagination.Meta, error) {
	if !validMediaWindow(filter.CameraID, filter.From, filter.To) {
		return nil, pagination.Meta{}, interfaces.ErrInvalidArgument
	}
	if u.ReplaySessions == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	return u.ReplaySessions.ListReplaySessions(ctx, rctx, p, filter)
}
