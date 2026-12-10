package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	cameragrouprepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/camera_group"
)

func (u Usecase) CreateCameraGroup(ctx context.Context, rctx requestcontext.RequestContext, params cameragrouprepo.CreateParams) (cameragroupentity.CameraGroup, error) {
	if u.CameraGroups == nil {
		return cameragroupentity.CameraGroup{}, interfaces.ErrUnavailable
	}
	return u.CameraGroups.CreateCameraGroup(ctx, rctx, params)
}
