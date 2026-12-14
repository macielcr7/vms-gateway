package grpcdb

import (
	"context"
	"errors"

	"google.golang.org/protobuf/types/known/timestamppb"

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

	return toDomainActivityLogs(resp.GetItems()), pagination.Meta{
		Page:    p.Page,
		PerPage: p.PerPage,
		Total:   resp.GetTotal(),
	}, nil
}

// ListPage loads one cursor page of auth activity logs without a total.
func (r *Repository) ListPage(ctx context.Context, rctx requestcontext.RequestContext, filter activitylogrepo.ListFilter, before *activitylogrepo.Cursor) ([]activitylogrepo.ActivityLog, *activitylogrepo.Cursor, error) {
	req := &authpb.ListUserActivityLogsPageRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		UserId:  filter.UserID,
		Action:  filter.Action,
	}
	if before != nil {
		req.Before = &authpb.UserActivityLogCursor{CreatedAt: timestamppb.New(before.CreatedAt), LogId: before.LogID}
	}
	resp, err := r.client.Auth.ListUserActivityLogsPage(ctx, req)
	if err != nil {
		return nil, nil, grpcdbshared.MapGRPCError(err)
	}
	var next *activitylogrepo.Cursor
	if cursor := resp.GetNext(); cursor != nil {
		if cursor.GetLogId() == 0 || cursor.GetCreatedAt().CheckValid() != nil {
			return nil, nil, errors.New("invalid activity log cursor returned by Database")
		}
		next = &activitylogrepo.Cursor{CreatedAt: grpcdbshared.TsToTime(cursor.GetCreatedAt()), LogID: cursor.GetLogId()}
	}
	return toDomainActivityLogs(resp.GetItems()), next, nil
}

func (r *Repository) CountActivityLogs(ctx context.Context, rctx requestcontext.RequestContext, filter activitylogrepo.ListFilter) (uint64, error) {
	req := &authpb.CountUserActivityLogsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		UserId:  filter.UserID,
		Action:  filter.Action,
	}
	if !filter.CreatedSince.IsZero() {
		req.CreatedSince = timestamppb.New(filter.CreatedSince.UTC())
	}
	resp, err := r.client.Auth.CountUserActivityLogs(ctx, req)
	if err != nil {
		return 0, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetTotal(), nil
}

func toDomainActivityLogs(items []*authpb.UserActivityLog) []activitylogrepo.ActivityLog {
	out := make([]activitylogrepo.ActivityLog, 0, len(items))
	for _, item := range items {
		out = append(out, activitylogrepo.ActivityLog{
			ID:           item.GetId(),
			UserID:       item.GetUserId(),
			Action:       item.GetAction(),
			ResourceType: item.GetResourceType(),
			ResourceID:   item.GetResourceId(),
			DetailsJSON:  item.GetDetailsJson(),
			IPAddress:    item.GetIpAddress(),
			UserAgent:    item.GetUserAgent(),
			SessionID:    item.GetSessionId(),
			CreatedAt:    grpcdbshared.TsToTime(item.GetCreatedAt()),
		})
	}
	return out
}

var _ activitylogrepo.Repository = (*Repository)(nil)
var _ activitylogrepo.PageRepository = (*Repository)(nil)
