package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
)

type CameraBatchUpdateResultItem struct {
	CameraID uint64
	Status   string
	Message  string
}

type CameraBatchUpdateResult struct {
	GroupID uint64
	Total   uint32
	Updated uint32
	Failed  uint32
	Items   []CameraBatchUpdateResultItem
}

func (u Usecase) ApplyCameraGroupPatch(ctx context.Context, rctx requestcontext.RequestContext, groupID uint64, patch cameraentity.CameraPatch) (CameraBatchUpdateResult, error) {
	if u.CameraGroups == nil || u.Cameras == nil {
		return CameraBatchUpdateResult{}, interfaces.ErrUnavailable
	}
	if groupID == 0 || isEmptyCameraPatch(patch) {
		return CameraBatchUpdateResult{}, interfaces.ErrInvalidArgument
	}

	groupCameraIDs, err := u.resolveCameraGroupCameraIDs(ctx, rctx, groupID)
	if err != nil {
		return CameraBatchUpdateResult{}, err
	}
	return u.applyCameraPatchToIDs(ctx, rctx, groupID, groupCameraIDs, patch)
}

func isEmptyCameraPatch(patch cameraentity.CameraPatch) bool {
	return patch.DvrID == nil &&
		patch.Channel == nil &&
		patch.Name == nil &&
		patch.Description == nil &&
		patch.Model == nil &&
		patch.StreamType == nil &&
		patch.Status == nil &&
		patch.RecordingEnabled == nil &&
		patch.StreamingEnabled == nil &&
		patch.ContinuousStreamEnabled == nil
}

// GetVisibleCameraGroup returns a group owned by the current user or shared with the current role.
func (u Usecase) GetVisibleCameraGroup(ctx context.Context, rctx requestcontext.RequestContext, groupID uint64) (cameragroupentity.CameraGroup, error) {
	if u.CameraGroups == nil {
		return cameragroupentity.CameraGroup{}, interfaces.ErrUnavailable
	}
	groups, err := u.CameraGroups.ListCameraGroups(ctx, rctx)
	if err != nil {
		return cameragroupentity.CameraGroup{}, err
	}
	for _, item := range groups {
		if item.ID == groupID {
			return item, nil
		}
	}
	return cameragroupentity.CameraGroup{}, interfaces.ErrNotFound
}

func (u Usecase) resolveCameraGroupCameraIDs(ctx context.Context, rctx requestcontext.RequestContext, groupID uint64) ([]uint64, error) {
	group, err := u.GetVisibleCameraGroup(ctx, rctx, groupID)
	if err != nil {
		return nil, err
	}
	unique := uniqueCameraGroupCameraIDs(group.CameraIDs)
	if len(unique) == 0 {
		return nil, interfaces.ErrNotFound
	}
	return unique, nil
}

func uniqueCameraGroupCameraIDs(cameraIDs []uint64) []uint64 {
	seen := make(map[uint64]struct{}, len(cameraIDs))
	unique := make([]uint64, 0, len(cameraIDs))
	for _, cameraID := range cameraIDs {
		if cameraID == 0 {
			continue
		}
		if _, exists := seen[cameraID]; exists {
			continue
		}
		seen[cameraID] = struct{}{}
		unique = append(unique, cameraID)
	}
	return unique
}

func (u Usecase) applyCameraPatchToIDs(ctx context.Context, rctx requestcontext.RequestContext, groupID uint64, cameraIDs []uint64, patch cameraentity.CameraPatch) (CameraBatchUpdateResult, error) {
	result := CameraBatchUpdateResult{
		GroupID: groupID,
		Items:   make([]CameraBatchUpdateResultItem, 0, len(cameraIDs)),
	}

	for _, cameraID := range cameraIDs {
		result.Total++

		if _, err := u.Cameras.UpdateCamera(ctx, rctx, cameraID, patch); err != nil {
			result.Failed++
			result.Items = append(result.Items, CameraBatchUpdateResultItem{
				CameraID: cameraID,
				Status:   "error",
				Message:  err.Error(),
			})
			continue
		}

		result.Updated++
		result.Items = append(result.Items, CameraBatchUpdateResultItem{
			CameraID: cameraID,
			Status:   "updated",
		})
	}

	return result, nil
}
