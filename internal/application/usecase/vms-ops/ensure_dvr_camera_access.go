package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

// EnsureDvrCameraAccess checks whether the DVR and its selected cameras are still in scope.
func (u Usecase) EnsureDvrCameraAccess(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64, cameraIDs []uint64) error {
	if u.Cameras == nil {
		return interfaces.ErrUnavailable
	}
	cameras, err := u.Cameras.ListCamerasByDvr(ctx, rctx, dvrID)
	if err != nil {
		return err
	}
	visible := make(map[uint64]struct{}, len(cameras))
	for _, camera := range cameras {
		visible[camera.ID] = struct{}{}
	}
	for _, id := range cameraIDs {
		if _, ok := visible[id]; !ok {
			return interfaces.ErrNotFound
		}
	}
	return nil
}
