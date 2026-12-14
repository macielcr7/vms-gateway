package replaysession

import (
	"context"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	replaysessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type ListFilter struct {
	From     *time.Time
	To       *time.Time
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
}

type CaptureResult struct {
	Accepted bool
	Changed  bool
}

type CaptureRepository interface {
	ReserveReplayRecovery(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID, expectedGeneration uint64) (replaysessionentity.ReplaySession, bool, error)
	UpdateReplayCapture(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID, generation uint64, status, captureError, sourceFrameRate string) (CaptureResult, error)
}
