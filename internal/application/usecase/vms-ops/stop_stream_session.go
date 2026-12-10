package vmsops

import (
	"context"
	"log/slog"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
)

type StopStreamSessionOutput struct {
	Session        livestreamsessionentity.LiveStreamSession
	ActiveSessions uint32
	ProducerAction string
	Message        string
}

func (u Usecase) StopStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (StopStreamSessionOutput, error) {
	if u.LiveStreamSessions == nil || u.Cameras == nil || u.Engine == nil {
		return StopStreamSessionOutput{}, interfaces.ErrUnavailable
	}

	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()
	release, err := u.batchAdmission().acquireControl(ctx)
	if err != nil {
		return StopStreamSessionOutput{}, err
	}
	defer release()

	expirer, ok := u.LiveStreamSessions.(interface {
		ExpireLiveStreamSession(context.Context, requestcontext.RequestContext, uint64) (livestreamsessionentity.DeleteResult, error)
	})
	if !ok {
		return StopStreamSessionOutput{}, interfaces.ErrUnavailable
	}
	deleted, err := expirer.ExpireLiveStreamSession(ctx, rctx, sessionID)
	if err != nil {
		return StopStreamSessionOutput{}, err
	}
	if !deleted.Deleted {
		return StopStreamSessionOutput{}, interfaces.ErrNotFound
	}

	out := StopStreamSessionOutput{
		Session:        deleted.Session,
		ProducerAction: "still_active",
	}

	activeSessions, err := u.LiveStreamSessions.CountActiveLiveStreamSessionsByCamera(ctx, rctx, deleted.Session.CameraID)
	if err != nil {
		return StopStreamSessionOutput{}, err
	}
	out.ActiveSessions = activeSessions

	if activeSessions > 0 {
		if repo, ok := u.LiveStreamSessions.(expiredSessionRepository); ok {
			if _, _, err := repo.DeferExpiredLiveStreamSession(ctx, rctx, sessionID); err != nil {
				slog.Warn("live stop marker deferral failed", "session_id", sessionID, "error", err)
			}
		}
		return out, nil
	}

	cam, err := u.Cameras.GetCamera(ctx, rctx, deleted.Session.CameraID)
	if err != nil {
		return StopStreamSessionOutput{}, err
	}
	if cam.ContinuousStreamEnabled {
		out.ProducerAction = "kept_alive"
		if repo, ok := u.LiveStreamSessions.(expiredSessionRepository); ok {
			if _, err := repo.DeleteExpiredLiveStreamSession(ctx, rctx, sessionID); err != nil {
				slog.Warn("live stop marker deletion failed", "session_id", sessionID, "error", err)
			}
		}
		return out, nil
	}

	if u.PauseLiveStreamReconciliation {
		out.ProducerAction = "stop_failed"
		out.Message = "reconciliation_paused"
		return out, nil
	}
	stopper, ok := u.Engine.(interfaces.IdleLiveStopper)
	if !ok {
		out.ProducerAction = "stop_failed"
		out.Message = "conditional_stop_unavailable"
		return out, nil
	}
	stopped, message, err := stopper.StopLiveIfIdle(ctx, rctx, interfaces.StopLiveInput{
		DvrID:    deleted.Session.DvrID,
		CameraID: deleted.Session.CameraID,
	})
	if err != nil {
		out.ProducerAction = "stop_failed"
		out.Message = err.Error()
		return out, nil
	}
	if !stopped {
		if message == "active_sessions" {
			out.ProducerAction = "still_active"
			out.ActiveSessions = 1
			return out, nil
		}
		out.ProducerAction = "stop_failed"
		if message == "" {
			message = "not_stopped"
		}
		out.Message = message
		return out, nil
	}

	out.ProducerAction = "stopped"
	out.Message = message
	if repo, ok := u.LiveStreamSessions.(expiredSessionRepository); ok {
		if _, err := repo.DeleteExpiredLiveStreamSession(ctx, rctx, sessionID); err != nil {
			slog.Warn("live stop marker deletion failed", "session_id", sessionID, "error", err)
		}
	}
	return out, nil
}
