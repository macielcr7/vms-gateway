package replaysession

import (
	"context"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	replaysessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type ListFilter struct {
	DvrID    uint64
	CameraID uint64
	Status   string
	Query    string
}

type Repository interface {
	ListReplaySessions(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, filter ListFilter) ([]replaysessionentity.ReplaySession, pagination.Meta, error)
	CreateReplaySession(ctx context.Context, rctx requestcontext.RequestContext, dvrID, cameraID, userID uint64, start, end time.Time, filePath string) (replaysessionentity.ReplaySession, error)
	GetReplaySession(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID uint64) (replaysessionentity.ReplaySession, error)
	UpdateReplaySessionStatus(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID uint64, status, conversionError, sourceFrameRate string) error
	ResetReplaySessionForRecover(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID uint64) error
}
