package camera

import (
	"context"

	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type Repository interface {
	ListCameras(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, dvrID uint64, status cameraentity.CameraStatus, channel uint32) ([]cameraentity.Camera, pagination.Meta, error)
	GetCamera(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64) (cameraentity.Camera, error)
	CreateCamera(ctx context.Context, rctx requestcontext.RequestContext, in cameraentity.Camera) (cameraentity.Camera, error)
	UpdateCamera(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64, patch cameraentity.CameraPatch) (cameraentity.Camera, error)
	DeleteCamera(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64) (bool, error)

	ListCamerasByDvr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) ([]cameraentity.Camera, error)
}
