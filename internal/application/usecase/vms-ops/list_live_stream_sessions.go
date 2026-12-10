package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	livestreamsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_stream_session"
)

func (u Usecase) ListLiveStreamSessions(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, filter livestreamsessionrepo.ListFilter) ([]livestreamsessionentity.LiveStreamSession, pagination.Meta, error) {
	if u.LiveStreamSessions == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	return u.LiveStreamSessions.ListLiveStreamSessions(ctx, rctx, p, filter)
}
