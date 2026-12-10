package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	replaysessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
)

func (u Usecase) GetReplaySession(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID uint64) (replaysessionentity.ReplaySession, error) {
	if u.ReplaySessions == nil {
		return replaysessionentity.ReplaySession{}, interfaces.ErrUnavailable
	}
	if replaySessionID == 0 {
		return replaysessionentity.ReplaySession{}, interfaces.ErrInvalidArgument
	}
	return u.ReplaySessions.GetReplaySession(ctx, rctx, replaySessionID)
}
