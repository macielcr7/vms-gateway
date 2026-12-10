package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livewalllayoutentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_wall_layout"
)

func (u Usecase) ListLiveWallLayouts(ctx context.Context, rctx requestcontext.RequestContext) ([]livewalllayoutentity.LiveWallLayout, error) {
	if u.LiveWallLayouts == nil {
		return nil, interfaces.ErrUnavailable
	}
	return u.LiveWallLayouts.ListLiveWallLayouts(ctx, rctx)
}
