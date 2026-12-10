package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
)

func (u Usecase) GetLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.LiveStreamSession, error) {
	if u.LiveStreamSessions == nil {
		return livestreamsessionentity.LiveStreamSession{}, interfaces.ErrUnavailable
	}
	return u.LiveStreamSessions.GetLiveStreamSession(ctx, rctx, sessionID)
}
