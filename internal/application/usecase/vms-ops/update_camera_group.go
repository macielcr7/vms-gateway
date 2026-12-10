package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	cameragrouprepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/camera_group"
)

func (u Usecase) UpdateCameraGroup(ctx context.Context, rctx requestcontext.RequestContext, groupID uint64, params cameragrouprepo.UpdateParams) (cameragroupentity.CameraGroup, error) {
	if u.CameraGroups == nil {
		return cameragroupentity.CameraGroup{}, interfaces.ErrUnavailable
	}
	return u.CameraGroups.UpdateCameraGroup(ctx, rctx, groupID, params)
}
