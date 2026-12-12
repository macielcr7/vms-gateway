package grpcdb

import (
	"context"
	"fmt"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	domainpagination "github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	corepb "github.com/macielcr7/vms-proto-go/gen/database/core"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) ListCameras(ctx context.Context, rctx requestcontext.RequestContext, p domainpagination.Pagination, dvrID uint64, status camera.CameraStatus, channel uint32) ([]camera.Camera, domainpagination.Meta, error) {
	resp, err := r.client.Catalog.ListCameras(ctx, &catalogpb.ListCamerasRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Pagination: &catalogpb.PaginationRequest{
			Page:    p.Page,
			PerPage: p.PerPage,
			Sort:    p.Sort,
			Order:   p.Order,
			Query:   p.Query,
		},
		DvrId:   dvrID,
		Status:  grpcdbshared.ToCommonCameraStatus(status),
		Channel: channel,
	})
	if err != nil {
		return nil, domainpagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}

	out := make([]camera.Camera, 0, len(resp.GetItems()))
	for _, it := range resp.GetItems() {
		if it == nil {
			continue
		}
		out = append(out, camera.Camera{
			ID:                      it.Id,
			DvrID:                   it.DvrId,
			DvrName:                 it.GetDvrName(),
			Channel:                 it.Channel,
			Name:                    it.Name,
			Description:             it.Description,
			Model:                   it.Model,
			StreamType:              grpcdbshared.ToPortsStreamType(it.StreamType),
			Status:                  grpcdbshared.ToPortsCameraStatus(it.Status),
			RecordingEnabled:        it.RecordingEnabled,
			StreamingEnabled:        it.StreamingEnabled,
			ContinuousStreamEnabled: it.ContinuousStreamEnabled,
			CreatedAt:               grpcdbshared.TsToTime(it.CreatedAt),
			UpdatedAt:               grpcdbshared.TsToTime(it.UpdatedAt),
		})
	}

	meta := domainpagination.Meta{}
	if resp.GetMeta() != nil {
		meta = domainpagination.Meta{Page: resp.Meta.Page, PerPage: resp.Meta.PerPage, Total: resp.Meta.Total}
	}
	return out, meta, nil
}

func (r *Repository) CountCameras(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64, status string, channel *uint32, query string) (uint64, error) {
	req := &catalogpb.CountCamerasRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		DvrId:   dvrID,
		Status:  grpcdbshared.ToCommonCameraStatus(camera.CameraStatus(status)),
		Query:   query,
	}
	if channel != nil {
		req.Channel = *channel
	}

	resp, err := r.client.Catalog.CountCameras(ctx, req)
	if err != nil {
		return 0, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetTotal(), nil
}

func (r *Repository) GetCamera(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64) (camera.Camera, error) {
	resp, err := r.client.Core.GetCamera(ctx, &corepb.GetCameraRequest{
		Context:  grpcdbshared.ToCommonRequestContext(rctx),
		CameraId: cameraID,
	})
	if err != nil {
		return camera.Camera{}, grpcdbshared.MapGRPCError(err)
	}
	cam := resp.GetCamera()
	if cam == nil {
		return camera.Camera{}, fmt.Errorf("missing camera in response")
	}
	return camera.Camera{
		ID:                      cam.Id,
		DvrID:                   cam.DvrId,
		Channel:                 cam.Channel,
		Name:                    cam.Name,
		Description:             cam.Description,
		Model:                   cam.Model,
		StreamType:              grpcdbshared.ToPortsStreamType(cam.StreamType),
		Status:                  grpcdbshared.ToPortsCameraStatus(cam.Status),
		RecordingEnabled:        cam.RecordingEnabled,
		StreamingEnabled:        cam.StreamingEnabled,
		ContinuousStreamEnabled: cam.ContinuousStreamEnabled,
		CreatedAt:               grpcdbshared.TsToTime(cam.CreatedAt),
		UpdatedAt:               grpcdbshared.TsToTime(cam.UpdatedAt),
	}, nil
}

func (r *Repository) CreateCamera(ctx context.Context, rctx requestcontext.RequestContext, in camera.Camera) (camera.Camera, error) {
	resp, err := r.client.Catalog.CreateCamera(ctx, &catalogpb.CreateCameraRequest{
		Context:                 grpcdbshared.ToCommonRequestContext(rctx),
		DvrId:                   in.DvrID,
		Channel:                 in.Channel,
		Name:                    in.Name,
		Description:             in.Description,
		Model:                   in.Model,
		StreamType:              grpcdbshared.ToCommonStreamType(in.StreamType),
		Status:                  grpcdbshared.ToCommonCameraStatus(in.Status),
		RecordingEnabled:        in.RecordingEnabled,
		StreamingEnabled:        in.StreamingEnabled,
		ContinuousStreamEnabled: in.ContinuousStreamEnabled,
	})
	if err != nil {
		return camera.Camera{}, grpcdbshared.MapGRPCError(err)
	}
	cam := resp.GetCamera()
	if cam == nil {
		return camera.Camera{}, fmt.Errorf("missing camera in response")
	}
	return r.GetCamera(ctx, rctx, cam.Id)
}

func (r *Repository) UpdateCamera(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64, patch camera.CameraPatch) (camera.Camera, error) {
	req := &catalogpb.UpdateCameraRequest{
		Context:  grpcdbshared.ToCommonRequestContext(rctx),
		CameraId: cameraID,
	}
	req.DvrId = patch.DvrID
	req.Channel = patch.Channel
	req.Name = patch.Name
	req.Description = patch.Description
	req.Model = patch.Model
	if patch.StreamType != nil {
		st := grpcdbshared.ToCommonStreamType(*patch.StreamType)
		req.StreamType = &st
	}
	if patch.Status != nil {
		st := grpcdbshared.ToCommonCameraStatus(*patch.Status)
		req.Status = &st
	}
	req.RecordingEnabled = patch.RecordingEnabled
	req.StreamingEnabled = patch.StreamingEnabled
	req.ContinuousStreamEnabled = patch.ContinuousStreamEnabled

	resp, err := r.client.Catalog.UpdateCamera(ctx, req)
	if err != nil {
		return camera.Camera{}, grpcdbshared.MapGRPCError(err)
	}
	cam := resp.GetCamera()
	if cam == nil {
		return camera.Camera{}, fmt.Errorf("missing camera in response")
	}
	return r.GetCamera(ctx, rctx, cam.Id)
}

func (r *Repository) DeleteCamera(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64) (bool, error) {
	resp, err := r.client.Catalog.DeleteCamera(ctx, &catalogpb.DeleteCameraRequest{
		Context:  grpcdbshared.ToCommonRequestContext(rctx),
		CameraId: cameraID,
	})
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetDeleted(), nil
}

func (r *Repository) ListCamerasByDvr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) ([]camera.Camera, error) {
	resp, err := r.client.Core.ListCamerasByDvr(ctx, &corepb.ListCamerasByDvrRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		DvrId:   dvrID,
	})
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}
	out := make([]camera.Camera, 0, len(resp.GetCameras()))
	for _, cam := range resp.GetCameras() {
		if cam == nil {
			continue
		}
		out = append(out, camera.Camera{
			ID:                      cam.Id,
			DvrID:                   cam.DvrId,
			Channel:                 cam.Channel,
			Name:                    cam.Name,
			Description:             cam.Description,
			Model:                   cam.Model,
			StreamType:              grpcdbshared.ToPortsStreamType(cam.StreamType),
			Status:                  grpcdbshared.ToPortsCameraStatus(cam.Status),
			RecordingEnabled:        cam.RecordingEnabled,
			StreamingEnabled:        cam.StreamingEnabled,
			ContinuousStreamEnabled: cam.ContinuousStreamEnabled,
			CreatedAt:               grpcdbshared.TsToTime(cam.CreatedAt),
			UpdatedAt:               grpcdbshared.TsToTime(cam.UpdatedAt),
		})
	}
	return out, nil
}
