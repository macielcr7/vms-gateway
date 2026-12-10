package camera_group

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
)

type CreateParams struct {
	Name           string
	DvrID          uint64
	CameraIDs      []uint64
	SharedWithRole bool
}

type UpdateParams struct {
	Name           string
	DvrID          uint64
	CameraIDs      []uint64
	SharedWithRole bool
}

type Repository interface {
	ListCameraGroups(ctx context.Context, rctx requestcontext.RequestContext) ([]cameragroupentity.CameraGroup, error)
	CreateCameraGroup(ctx context.Context, rctx requestcontext.RequestContext, params CreateParams) (cameragroupentity.CameraGroup, error)
	UpdateCameraGroup(ctx context.Context, rctx requestcontext.RequestContext, groupID uint64, params UpdateParams) (cameragroupentity.CameraGroup, error)
	DeleteCameraGroup(ctx context.Context, rctx requestcontext.RequestContext, groupID uint64) (bool, error)
}
