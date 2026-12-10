package live_stream_session

import (
	"context"
	"time"

	cameratype "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type ListFilter struct {
	DvrID      uint64
	CameraID   uint64
	OnlyActive bool
}

type StreamStatePatch struct {
	RequestedStreamType cameratype.StreamType
	EffectiveStreamType cameratype.StreamType
	Reason              string
	SwitchedAt          time.Time
}

type Repository interface {
	CreateLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error)
	ListLiveStreamSessions(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, filter ListFilter) ([]livestreamsessionentity.LiveStreamSession, pagination.Meta, error)
	GetLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.LiveStreamSession, error)
	RenewLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64, streamID *string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error)
	UpdateLiveStreamSessionStreamState(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64, patch StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error)
	DeleteLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error)
	CountActiveLiveStreamSessionsByCamera(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64) (uint32, error)
	ListExpiredLiveStreamSessions(ctx context.Context, rctx requestcontext.RequestContext, limit uint32) ([]livestreamsessionentity.LiveStreamSession, error)
}
