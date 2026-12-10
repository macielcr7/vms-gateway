package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	evidenceartifactentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/evidence_artifact"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	evidenceartifactrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/evidence_artifact"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) ListEvidenceArtifacts(ctx context.Context, rctx requestcontext.RequestContext, filter evidenceartifactrepo.ListFilter, p pagination.Pagination) ([]evidenceartifactentity.EvidenceArtifact, pagination.Meta, error) {
	resp, err := r.client.Media.ListEvidenceArtifacts(ctx, &mediapb.ListEvidenceArtifactsRequest{
		Context:   grpcdbshared.ToCommonRequestContext(rctx),
		Page:      p.Page,
		PerPage:   p.PerPage,
		Sort:      p.Sort,
		Order:     p.Order,
		Query:     p.Query,
		Kind:      filter.Kind,
		AssetKind: filter.AssetKind,
		DvrId:     filter.DvrID,
		CameraId:  filter.CameraID,
		UserId:    filter.UserID,
		Status:    filter.Status,
	})
	if err != nil {
		return nil, pagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}

	items := make([]evidenceartifactentity.EvidenceArtifact, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		mapped, mapErr := mapEvidenceArtifact(item)
		if mapErr != nil {
			return nil, pagination.Meta{}, mapErr
		}
		items = append(items, mapped)
	}

	return items, pagination.Meta{
		Page:    resp.GetPage(),
		PerPage: resp.GetPerPage(),
		Total:   resp.GetTotal(),
	}, nil
}

func (r *Repository) GetEvidenceArtifact(ctx context.Context, rctx requestcontext.RequestContext, kind string, id uint64) (evidenceartifactentity.EvidenceArtifact, error) {
	resp, err := r.client.Media.GetEvidenceArtifact(ctx, &mediapb.GetEvidenceArtifactRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Kind:    kind,
		Id:      id,
	})
	if err != nil {
		return evidenceartifactentity.EvidenceArtifact{}, grpcdbshared.MapGRPCError(err)
	}
	return mapEvidenceArtifact(resp.GetArtifact())
}

func (r *Repository) CreateEvidenceArtifact(ctx context.Context, rctx requestcontext.RequestContext, params evidenceartifactrepo.CreateParams) (evidenceartifactentity.EvidenceArtifact, error) {
	resp, err := r.client.Media.CreateEvidenceArtifact(ctx, &mediapb.CreateEvidenceArtifactRequest{
		Context:           grpcdbshared.ToCommonRequestContext(rctx),
		Kind:              params.Kind,
		AssetKind:         params.AssetKind,
		AssetId:           params.AssetID,
		DvrId:             params.DvrID,
		CameraId:          params.CameraID,
		UserId:            params.UserID,
		Status:            params.Status,
		StatusMessage:     params.StatusMessage,
		FileName:          params.FileName,
		FilePath:          params.FilePath,
		ContentType:       params.ContentType,
		FileSize:          params.FileSize,
		SnapshotAtSeconds: params.SnapshotAtSeconds,
		ClipStartSeconds:  params.ClipStartSeconds,
		ClipEndSeconds:    params.ClipEndSeconds,
	})
	if err != nil {
		return evidenceartifactentity.EvidenceArtifact{}, grpcdbshared.MapGRPCError(err)
	}
	return mapEvidenceArtifact(resp.GetArtifact())
}

func mapEvidenceArtifact(item *mediapb.EvidenceArtifact) (evidenceartifactentity.EvidenceArtifact, error) {
	if item == nil {
		return evidenceartifactentity.EvidenceArtifact{}, fmt.Errorf("missing evidence artifact in response")
	}
	return evidenceartifactentity.EvidenceArtifact{
		ID:                item.GetId(),
		Kind:              item.GetKind(),
		AssetKind:         item.GetAssetKind(),
		AssetID:           item.GetAssetId(),
		DvrID:             item.GetDvrId(),
		CameraID:          item.GetCameraId(),
		UserID:            item.GetUserId(),
		Status:            item.GetStatus(),
		StatusMessage:     item.GetStatusMessage(),
		FileName:          item.GetFileName(),
		FilePath:          item.GetFilePath(),
		ContentType:       item.GetContentType(),
		FileSize:          item.GetFileSize(),
		SnapshotAtSeconds: item.GetSnapshotAtSeconds(),
		ClipStartSeconds:  item.GetClipStartSeconds(),
		ClipEndSeconds:    item.GetClipEndSeconds(),
		CreatedAt:         grpcdbshared.TsToTime(item.GetCreatedAt()),
		UpdatedAt:         grpcdbshared.TsToTime(item.GetUpdatedAt()),
	}, nil
}
