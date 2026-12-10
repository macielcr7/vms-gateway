package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
)

func (u Usecase) HeartbeatStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64, streamID *string) (livestreamsessionentity.LiveStreamSession, error) {
	if u.LiveStreamSessions == nil {
		return livestreamsessionentity.LiveStreamSession{}, interfaces.ErrUnavailable
	}

	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()
	release, err := u.batchAdmission().acquireControl(ctx)
	if err != nil {
		return livestreamsessionentity.LiveStreamSession{}, err
	}
	defer release()

	return u.LiveStreamSessions.RenewLiveStreamSession(ctx, rctx, sessionID, streamID, u.LiveStreamSessionTTLSeconds)
}
