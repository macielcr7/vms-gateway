package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livewalllayoutentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_wall_layout"
	livewalllayoutrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_wall_layout"
)

func (u Usecase) CreateLiveWallLayout(ctx context.Context, rctx requestcontext.RequestContext, params livewalllayoutrepo.CreateParams) (livewalllayoutentity.LiveWallLayout, error) {
	if u.LiveWallLayouts == nil {
		return livewalllayoutentity.LiveWallLayout{}, interfaces.ErrUnavailable
	}
	return u.LiveWallLayouts.CreateLiveWallLayout(ctx, rctx, params)
}
