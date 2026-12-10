package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livewalllayoutentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_wall_layout"
	livewalllayoutrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_wall_layout"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) ListLiveWallLayouts(ctx context.Context, rctx requestcontext.RequestContext) ([]livewalllayoutentity.LiveWallLayout, error) {
	resp, err := r.client.Media.ListLiveWallLayouts(ctx, &mediapb.ListLiveWallLayoutsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		UserId:  rctx.UserID,
		RoleId:  rctx.RoleID,
	})
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}

	items := make([]livewalllayoutentity.LiveWallLayout, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		mapped, mapErr := mapLiveWallLayout(item)
		if mapErr != nil {
			return nil, mapErr
		}
		items = append(items, mapped)
	}
	return items, nil
}

func (r *Repository) CreateLiveWallLayout(ctx context.Context, rctx requestcontext.RequestContext, params livewalllayoutrepo.CreateParams) (livewalllayoutentity.LiveWallLayout, error) {
	resp, err := r.client.Media.CreateLiveWallLayout(ctx, &mediapb.CreateLiveWallLayoutRequest{
		Context:        grpcdbshared.ToCommonRequestContext(rctx),
		OwnerUserId:    rctx.UserID,
		SharedRoleId:   sharedRoleID(rctx, params.SharedWithRole),
		Name:           params.Name,
		DvrId:          params.DvrID,
		GridPreset:     params.GridPreset,
		CameraIds:      append([]uint64(nil), params.CameraIDs...),
		SharedWithRole: params.SharedWithRole,
	})
	if err != nil {
		return livewalllayoutentity.LiveWallLayout{}, grpcdbshared.MapGRPCError(err)
	}
	return mapLiveWallLayout(resp.GetLayout())
}

func (r *Repository) UpdateLiveWallLayout(ctx context.Context, rctx requestcontext.RequestContext, layoutID uint64, params livewalllayoutrepo.UpdateParams) (livewalllayoutentity.LiveWallLayout, error) {
	resp, err := r.client.Media.UpdateLiveWallLayout(ctx, &mediapb.UpdateLiveWallLayoutRequest{
		Context:        grpcdbshared.ToCommonRequestContext(rctx),
		LayoutId:       layoutID,
		OwnerUserId:    rctx.UserID,
		SharedRoleId:   sharedRoleID(rctx, params.SharedWithRole),
		Name:           params.Name,
		DvrId:          params.DvrID,
		GridPreset:     params.GridPreset,
		CameraIds:      append([]uint64(nil), params.CameraIDs...),
		SharedWithRole: params.SharedWithRole,
	})
	if err != nil {
		return livewalllayoutentity.LiveWallLayout{}, grpcdbshared.MapGRPCError(err)
	}
	return mapLiveWallLayout(resp.GetLayout())
}

func (r *Repository) DeleteLiveWallLayout(ctx context.Context, rctx requestcontext.RequestContext, layoutID uint64) (bool, error) {
	resp, err := r.client.Media.DeleteLiveWallLayout(ctx, &mediapb.DeleteLiveWallLayoutRequest{
		Context:     grpcdbshared.ToCommonRequestContext(rctx),
		LayoutId:    layoutID,
		OwnerUserId: rctx.UserID,
	})
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetDeleted(), nil
}

func mapLiveWallLayout(item *mediapb.LiveWallLayout) (livewalllayoutentity.LiveWallLayout, error) {
	if item == nil {
		return livewalllayoutentity.LiveWallLayout{}, fmt.Errorf("missing live wall layout in response")
	}
	out := livewalllayoutentity.LiveWallLayout{
		ID:             item.GetId(),
		Name:           item.GetName(),
		OwnerUserID:    item.GetOwnerUserId(),
		DvrID:          item.GetDvrId(),
		GridPreset:     item.GetGridPreset(),
		CameraIDs:      append([]uint64(nil), item.GetCameraIds()...),
		SharedWithRole: item.GetSharedWithRole(),
		CreatedAt:      grpcdbshared.TsToTime(item.GetCreatedAt()),
		UpdatedAt:      grpcdbshared.TsToTime(item.GetUpdatedAt()),
	}
	if item.SharedRoleId != nil {
		out.SharedRoleID = item.GetSharedRoleId()
	}
	return out, nil
}

func sharedRoleID(rctx requestcontext.RequestContext, enabled bool) uint64 {
	if !enabled {
		return 0
	}
	return rctx.RoleID
}
