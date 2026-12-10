package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

func (u Usecase) DeleteLiveWallLayout(ctx context.Context, rctx requestcontext.RequestContext, layoutID uint64) (bool, error) {
	if u.LiveWallLayouts == nil {
		return false, interfaces.ErrUnavailable
	}
	return u.LiveWallLayouts.DeleteLiveWallLayout(ctx, rctx, layoutID)
}
