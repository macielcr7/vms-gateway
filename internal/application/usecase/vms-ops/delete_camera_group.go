package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

func (u Usecase) DeleteCameraGroup(ctx context.Context, rctx requestcontext.RequestContext, groupID uint64) (bool, error) {
	if u.CameraGroups == nil {
		return false, interfaces.ErrUnavailable
	}
	return u.CameraGroups.DeleteCameraGroup(ctx, rctx, groupID)
}
