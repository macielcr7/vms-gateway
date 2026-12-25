package grpcdb

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameratype "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
	domainpagination "github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	livestreamsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_stream_session"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	"github.com/macielcr7/vms-gateway/internal/infra/service/shared/grpcmeta"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) CreateLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error) {
	req := &mediapb.CreateLiveStreamSessionRequest{
		Context:    grpcdbshared.ToCommonRequestContext(rctx),
		DvrId:      dvrID,
		CameraId:   cameraID,
		UserId:     userID,
		TtlSeconds: ttlSeconds,
	}
	if streamID != "" {
		req.StreamId = &streamID
	}

	started := time.Now()
	resp, err := r.client.Media.CreateLiveStreamSession(ctx, req)
	if err != nil {
		grpcmeta.LogLiveDeadline(ctx, "create_session", started, err)
		return livestreamsessionentity.LiveStreamSession{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetLiveStreamSession() == nil {
		return livestreamsessionentity.LiveStreamSession{}, fmt.Errorf("missing live_stream_session in response")
	}
	return mapEntity(resp.GetLiveStreamSession()), nil
}

func (r *Repository) ListLiveStreamSessions(ctx context.Context, rctx requestcontext.RequestContext, p domainpagination.Pagination, filter livestreamsessionrepo.ListFilter) ([]livestreamsessionentity.LiveStreamSession, domainpagination.Meta, error) {
	started := time.Now()
	resp, err := r.client.Media.ListLiveStreamSessions(ctx, &mediapb.ListLiveStreamSessionsRequest{
		Context:    grpcdbshared.ToCommonRequestContext(rctx),
		Page:       p.Page,
		PerPage:    p.PerPage,
		DvrId:      filter.DvrID,
		CameraId:   filter.CameraID,
		OnlyActive: filter.OnlyActive,
	})
	if err != nil {
		grpcmeta.LogLiveDeadline(ctx, "load_session_state", started, err)
		return nil, domainpagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}

	items := make([]livestreamsessionentity.LiveStreamSession, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		items = append(items, mapEntity(item))
	}

	return items, domainpagination.Meta{Page: resp.GetPage(), PerPage: resp.GetPerPage(), Total: resp.GetTotal()}, nil
}

func (r *Repository) GetLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.LiveStreamSession, error) {
	resp, err := r.client.Media.GetLiveStreamSession(ctx, &mediapb.GetLiveStreamSessionRequest{
		Context:   grpcdbshared.ToCommonRequestContext(rctx),
		SessionId: sessionID,
	})
	if err != nil {
		return livestreamsessionentity.LiveStreamSession{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetLiveStreamSession() == nil {
		return livestreamsessionentity.LiveStreamSession{}, fmt.Errorf("missing live_stream_session in response")
	}
	return mapEntity(resp.GetLiveStreamSession()), nil
}

func (r *Repository) RenewLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64, streamID *string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error) {
	req := &mediapb.RenewLiveStreamSessionRequest{
		Context:    grpcdbshared.ToCommonRequestContext(rctx),
		SessionId:  sessionID,
		TtlSeconds: ttlSeconds,
	}
	if streamID != nil {
		req.StreamId = streamID
	}

	started := time.Now()
	resp, err := r.client.Media.RenewLiveStreamSession(ctx, req)
	if err != nil {
		grpcmeta.LogLiveDeadline(ctx, "renew_session", started, err)
		return livestreamsessionentity.LiveStreamSession{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetLiveStreamSession() == nil {
		return livestreamsessionentity.LiveStreamSession{}, fmt.Errorf("missing live_stream_session in response")
	}
	return mapEntity(resp.GetLiveStreamSession()), nil
}

func (r *Repository) UpdateLiveStreamSessionStreamState(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64, patch livestreamsessionrepo.StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error) {
	req := &mediapb.UpdateLiveStreamSessionStreamStateRequest{
		Context:             grpcdbshared.ToCommonRequestContext(rctx),
		SessionId:           sessionID,
		RequestedStreamType: toProtoStreamType(patch.RequestedStreamType),
		EffectiveStreamType: toProtoStreamType(patch.EffectiveStreamType),
		Reason:              strings.TrimSpace(patch.Reason),
	}
	if !patch.SwitchedAt.IsZero() {
		req.SwitchedAt = timestamppb.New(patch.SwitchedAt)
	}

	started := time.Now()
	resp, err := r.client.Media.UpdateLiveStreamSessionStreamState(ctx, req)
	if err != nil {
		grpcmeta.LogLiveDeadline(ctx, "persist_session", started, err)
		return livestreamsessionentity.LiveStreamSession{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetLiveStreamSession() == nil {
		return livestreamsessionentity.LiveStreamSession{}, fmt.Errorf("missing live_stream_session in response")
	}
	return mapEntity(resp.GetLiveStreamSession()), nil
}

func (r *Repository) DeleteLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
	resp, err := r.client.Media.DeleteLiveStreamSession(ctx, &mediapb.DeleteLiveStreamSessionRequest{
		Context:   grpcdbshared.ToCommonRequestContext(rctx),
		SessionId: sessionID,
	})
	if err != nil {
		return livestreamsessionentity.DeleteResult{}, grpcdbshared.MapGRPCError(err)
	}
	result := livestreamsessionentity.DeleteResult{Deleted: resp.GetDeleted()}
	if resp.GetLiveStreamSession() != nil {
		result.Session = mapEntity(resp.GetLiveStreamSession())
	}
	return result, nil
}

// ExpireLiveStreamSession ends a viewer and retains an expired retry marker.
func (r *Repository) ExpireLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
	resp, err := r.client.Media.ExpireLiveStreamSession(ctx, &mediapb.ExpireLiveStreamSessionRequest{Context: grpcdbshared.ToCommonRequestContext(rctx), SessionId: sessionID})
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			return livestreamsessionentity.DeleteResult{}, interfaces.ErrUnavailable
		}
		return livestreamsessionentity.DeleteResult{}, grpcdbshared.MapGRPCError(err)
	}
	result := livestreamsessionentity.DeleteResult{Deleted: resp.GetExpired()}
	if resp.GetLiveStreamSession() != nil {
		result.Session = mapEntity(resp.GetLiveStreamSession())
	}
	return result, nil
}

// DeleteExpiredLiveStreamSession uses a separate RPC so old servers fail closed.
func (r *Repository) DeleteExpiredLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
	resp, err := r.client.Media.DeleteExpiredLiveStreamSession(ctx, &mediapb.DeleteExpiredLiveStreamSessionRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx), SessionId: sessionID,
	})
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			return livestreamsessionentity.DeleteResult{}, interfaces.ErrUnavailable
		}
		return livestreamsessionentity.DeleteResult{}, grpcdbshared.MapGRPCError(err)
	}
	result := livestreamsessionentity.DeleteResult{Deleted: resp.GetDeleted()}
	if resp.GetLiveStreamSession() != nil {
		result.Session = mapEntity(resp.GetLiveStreamSession())
	}
	return result, nil
}

// DeferExpiredLiveStreamSession preserves one retry marker and rotates the queue.
func (r *Repository) DeferExpiredLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (bool, uint32, error) {
	resp, err := r.client.Media.DeferExpiredLiveStreamSession(ctx, &mediapb.DeferExpiredLiveStreamSessionRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx), SessionId: sessionID,
	})
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			return false, 0, interfaces.ErrUnavailable
		}
		return false, 0, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetDeferred(), resp.GetPruned(), nil
}

func (r *Repository) CountActiveLiveStreamSessionsByCamera(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64) (uint32, error) {
	started := time.Now()
	resp, err := r.client.Media.CountActiveLiveStreamSessionsByCamera(ctx, &mediapb.CountActiveLiveStreamSessionsByCameraRequest{
		Context:  grpcdbshared.ToCommonRequestContext(rctx),
		CameraId: cameraID,
	})
	if err != nil {
		grpcmeta.LogLiveDeadline(ctx, "count_sessions", started, err)
		return 0, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetActiveSessions(), nil
}

func (r *Repository) ListExpiredLiveStreamSessions(ctx context.Context, rctx requestcontext.RequestContext, limit uint32) ([]livestreamsessionentity.LiveStreamSession, error) {
	resp, err := r.client.Media.ListExpiredLiveStreamSessions(ctx, &mediapb.ListExpiredLiveStreamSessionsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Limit:   limit,
	})
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}

	items := make([]livestreamsessionentity.LiveStreamSession, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		items = append(items, mapEntity(item))
	}
	return items, nil
}

func mapEntity(item *mediapb.LiveStreamSession) livestreamsessionentity.LiveStreamSession {
	return livestreamsessionentity.LiveStreamSession{
		ID:                  item.GetSessionId(),
		DvrID:               item.GetDvrId(),
		CameraID:            item.GetCameraId(),
		UserID:              item.GetUserId(),
		StreamID:            item.GetStreamId(),
		RequestedStreamType: fromProtoStreamType(item.GetRequestedStreamType()),
		EffectiveStreamType: fromProtoStreamType(item.GetEffectiveStreamType()),
		StreamSwitchReason:  item.GetStreamSwitchReason(),
		StreamSwitchedAt:    grpcdbshared.TsToTime(item.GetStreamSwitchedAt()),
		CreatedAt:           grpcdbshared.TsToTime(item.GetCreatedAt()),
		ExpiresAt:           grpcdbshared.TsToTime(item.GetExpiresAt()),
	}
}

func toProtoStreamType(value cameratype.StreamType) commonpb.StreamType {
	switch value {
	case cameratype.StreamTypeMain:
		return commonpb.StreamType_STREAM_TYPE_MAIN
	case cameratype.StreamTypeSub:
		return commonpb.StreamType_STREAM_TYPE_SUB
	default:
		return commonpb.StreamType_STREAM_TYPE_UNSPECIFIED
	}
}

func fromProtoStreamType(value commonpb.StreamType) cameratype.StreamType {
	switch value {
	case commonpb.StreamType_STREAM_TYPE_MAIN:
		return cameratype.StreamTypeMain
	case commonpb.StreamType_STREAM_TYPE_SUB:
		return cameratype.StreamTypeSub
	default:
		return ""
	}
}
