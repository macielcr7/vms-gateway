package grpcdb

import (
	"context"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) Create(ctx context.Context, rctx requestcontext.RequestContext, input activitylogrepo.CreateInput) (uint64, error) {
	resp, err := r.client.Auth.CreateUserActivityLog(ctx, &authpb.CreateUserActivityLogRequest{
		Context:      grpcdbshared.ToCommonRequestContext(rctx),
		UserId:       input.UserID,
		Action:       input.Action,
		ResourceType: input.ResourceType,
		ResourceId:   input.ResourceID,
		DetailsJson:  input.DetailsJSON,
		IpAddress:    input.IPAddress,
		UserAgent:    input.UserAgent,
		SessionId:    input.SessionID,
	})
	if err != nil {
		return 0, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetLogId(), nil
}

func (r *Repository) List(ctx context.Context, rctx requestcontext.RequestContext, filter activitylogrepo.ListFilter, p pagination.Pagination) ([]activitylogrepo.ActivityLog, pagination.Meta, error) {
	resp, err := r.client.Auth.ListUserActivityLogs(ctx, &authpb.ListUserActivityLogsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		UserId:  filter.UserID,
		Action:  filter.Action,
		Page:    p.Page,
		PerPage: p.PerPage,
	})
	if err != nil {
		return nil, pagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}

	items := make([]activitylogrepo.ActivityLog, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		createdAt := time.Time{}
		if item.GetCreatedAt() != nil {
			createdAt = item.GetCreatedAt().AsTime().UTC()
		}
		items = append(items, activitylogrepo.ActivityLog{
			ID:           item.GetId(),
			UserID:       item.GetUserId(),
			Action:       item.GetAction(),
			ResourceType: item.GetResourceType(),
			ResourceID:   item.GetResourceId(),
			DetailsJSON:  item.GetDetailsJson(),
			IPAddress:    item.GetIpAddress(),
			UserAgent:    item.GetUserAgent(),
			SessionID:    item.GetSessionId(),
			CreatedAt:    createdAt,
		})
	}

	return items, pagination.Meta{
		Page:    p.Page,
		PerPage: p.PerPage,
		Total:   resp.GetTotal(),
	}, nil
}

func (r *Repository) CountActivityLogs(ctx context.Context, rctx requestcontext.RequestContext, filter activitylogrepo.ListFilter) (uint64, error) {
	resp, err := r.client.Auth.CountUserActivityLogs(ctx, &authpb.CountUserActivityLogsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		UserId:  filter.UserID,
		Action:  filter.Action,
	})
	if err != nil {
		return 0, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetTotal(), nil
}

var _ activitylogrepo.Repository = (*Repository)(nil)
