package catalog

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

func (u Usecase) ListCameras(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, dvrID uint64, status camera.CameraStatus, channel uint32) ([]camera.Camera, pagination.Meta, error) {
	if u.Cameras == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	return u.Cameras.ListCameras(ctx, rctx, p, dvrID, status, channel)
}

func (u Usecase) GetCamera(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64) (camera.Camera, error) {
	if u.Cameras == nil {
		return camera.Camera{}, interfaces.ErrUnavailable
	}
	return u.Cameras.GetCamera(ctx, rctx, cameraID)
}

func (u Usecase) CreateCamera(ctx context.Context, rctx requestcontext.RequestContext, in camera.Camera) (camera.Camera, error) {
	if u.Cameras == nil {
		return camera.Camera{}, interfaces.ErrUnavailable
	}
	if err := in.Validate(); err != nil {
		return camera.Camera{}, interfaces.ErrInvalidArgument
	}
	return u.Cameras.CreateCamera(ctx, rctx, in)
}

func (u Usecase) UpdateCamera(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64, patch camera.CameraPatch) (camera.Camera, error) {
	if u.Cameras == nil {
		return camera.Camera{}, interfaces.ErrUnavailable
	}
	return u.Cameras.UpdateCamera(ctx, rctx, cameraID, patch)
}

func (u Usecase) DeleteCamera(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64) (bool, error) {
	if u.Cameras == nil {
		return false, interfaces.ErrUnavailable
	}
	return u.Cameras.DeleteCamera(ctx, rctx, cameraID)
}
