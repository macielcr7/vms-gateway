package live_wall_layout

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livewalllayoutentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_wall_layout"
)

type CreateParams struct {
	Name           string
	DvrID          uint64
	GridPreset     string
	CameraIDs      []uint64
	SharedWithRole bool
}

type UpdateParams struct {
	Name           string
	DvrID          uint64
	GridPreset     string
	CameraIDs      []uint64
	SharedWithRole bool
}

type Repository interface {
	ListLiveWallLayouts(ctx context.Context, rctx requestcontext.RequestContext) ([]livewalllayoutentity.LiveWallLayout, error)
	CreateLiveWallLayout(ctx context.Context, rctx requestcontext.RequestContext, params CreateParams) (livewalllayoutentity.LiveWallLayout, error)
	UpdateLiveWallLayout(ctx context.Context, rctx requestcontext.RequestContext, layoutID uint64, params UpdateParams) (livewalllayoutentity.LiveWallLayout, error)
	DeleteLiveWallLayout(ctx context.Context, rctx requestcontext.RequestContext, layoutID uint64) (bool, error)
}
