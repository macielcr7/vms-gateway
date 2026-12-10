package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	cameragrouprepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/camera_group"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) ListCameraGroups(ctx context.Context, rctx requestcontext.RequestContext) ([]cameragroupentity.CameraGroup, error) {
	resp, err := r.client.Media.ListCameraGroups(ctx, &mediapb.ListCameraGroupsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		UserId:  rctx.UserID,
		RoleId:  rctx.RoleID,
	})
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}

	items := make([]cameragroupentity.CameraGroup, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		mapped, mapErr := mapCameraGroup(item)
		if mapErr != nil {
			return nil, mapErr
		}
		items = append(items, mapped)
	}
	return items, nil
}

func (r *Repository) CreateCameraGroup(ctx context.Context, rctx requestcontext.RequestContext, params cameragrouprepo.CreateParams) (cameragroupentity.CameraGroup, error) {
	resp, err := r.client.Media.CreateCameraGroup(ctx, &mediapb.CreateCameraGroupRequest{
		Context:        grpcdbshared.ToCommonRequestContext(rctx),
		OwnerUserId:    rctx.UserID,
		SharedRoleId:   sharedRoleID(rctx, params.SharedWithRole),
		Name:           params.Name,
		DvrId:          params.DvrID,
		CameraIds:      append([]uint64(nil), params.CameraIDs...),
		SharedWithRole: params.SharedWithRole,
	})
	if err != nil {
		return cameragroupentity.CameraGroup{}, grpcdbshared.MapGRPCError(err)
	}
	return mapCameraGroup(resp.GetGroup())
}

func (r *Repository) UpdateCameraGroup(ctx context.Context, rctx requestcontext.RequestContext, groupID uint64, params cameragrouprepo.UpdateParams) (cameragroupentity.CameraGroup, error) {
	resp, err := r.client.Media.UpdateCameraGroup(ctx, &mediapb.UpdateCameraGroupRequest{
		Context:        grpcdbshared.ToCommonRequestContext(rctx),
		GroupId:        groupID,
		OwnerUserId:    rctx.UserID,
		SharedRoleId:   sharedRoleID(rctx, params.SharedWithRole),
		Name:           params.Name,
		DvrId:          params.DvrID,
		CameraIds:      append([]uint64(nil), params.CameraIDs...),
		SharedWithRole: params.SharedWithRole,
	})
	if err != nil {
		return cameragroupentity.CameraGroup{}, grpcdbshared.MapGRPCError(err)
	}
	return mapCameraGroup(resp.GetGroup())
}

func (r *Repository) DeleteCameraGroup(ctx context.Context, rctx requestcontext.RequestContext, groupID uint64) (bool, error) {
	resp, err := r.client.Media.DeleteCameraGroup(ctx, &mediapb.DeleteCameraGroupRequest{
		Context:     grpcdbshared.ToCommonRequestContext(rctx),
		GroupId:     groupID,
		OwnerUserId: rctx.UserID,
	})
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetDeleted(), nil
}

func mapCameraGroup(item *mediapb.CameraGroup) (cameragroupentity.CameraGroup, error) {
	if item == nil {
		return cameragroupentity.CameraGroup{}, fmt.Errorf("missing camera group in response")
	}
	out := cameragroupentity.CameraGroup{
		ID:                     item.GetId(),
		Name:                   item.GetName(),
		OwnerUserID:            item.GetOwnerUserId(),
		DvrID:                  item.GetDvrId(),
		RecordingProfileID:     item.GetRecordingProfileId(),
		RecordingRetentionDays: item.GetRecordingRetentionDays(),
		CameraIDs:              append([]uint64(nil), item.GetCameraIds()...),
		SharedWithRole:         item.GetSharedWithRole(),
		CreatedAt:              grpcdbshared.TsToTime(item.GetCreatedAt()),
		UpdatedAt:              grpcdbshared.TsToTime(item.GetUpdatedAt()),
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
