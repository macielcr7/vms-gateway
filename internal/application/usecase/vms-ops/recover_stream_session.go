package vmsops

import (
	"context"
	"log/slog"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
)

type RecoverStreamSessionResult struct {
	Session   livestreamsessionentity.LiveStreamSession
	Recovered bool
	Message   string
}

func (u Usecase) RecoverStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64, streamID *string) (RecoverStreamSessionResult, error) {
	if u.LiveStreamSessions == nil || u.Cameras == nil || u.Dvrs == nil || u.Engine == nil {
		return RecoverStreamSessionResult{}, interfaces.ErrUnavailable
	}

	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()

	session, err := u.LiveStreamSessions.RenewLiveStreamSession(ctx, rctx, sessionID, streamID, u.LiveStreamSessionTTLSeconds)
	if err != nil {
		return RecoverStreamSessionResult{}, err
	}

	cam, err := u.Cameras.GetCamera(ctx, rctx, session.CameraID)
	if err != nil {
		return RecoverStreamSessionResult{}, err
	}
	if cam.DvrID != session.DvrID {
		return RecoverStreamSessionResult{Session: session, Message: "camera_not_in_dvr"}, nil
	}
	if cam.Status == camera.CameraStatusOffline {
		u.emitCameraOfflineAlert(ctx, rctx, cam.ID, "recover_stream_session")
		return RecoverStreamSessionResult{Session: session, Message: "camera_offline"}, nil
	}
	if cam.Status != camera.CameraStatusActive {
		return RecoverStreamSessionResult{Session: session, Message: "camera_inactive"}, nil
	}
	if !cam.StreamingEnabled {
		return RecoverStreamSessionResult{Session: session, Message: "streaming_disabled"}, nil
	}
	streamType := normalizeSessionStreamType(session, cam.StreamType)
	previousSession := session

	dvr, err := u.Dvrs.GetDvrRuntime(ctx, rctx, session.DvrID)
	if err != nil {
		return RecoverStreamSessionResult{}, err
	}
	if dvr.Status == dvrentity.DvrStatusOffline {
		u.emitDvrOfflineAlert(ctx, rctx, dvr.ID, "recover_stream_session")
		return RecoverStreamSessionResult{Session: session, Message: "dvr_offline"}, nil
	}

	accepted, message, recoveredStreamID, err := u.Engine.StartLive(ctx, rctx, interfaces.StartLiveInput{
		Dvr:        toEngineDvrRuntime(dvr),
		CameraID:   cam.ID,
		Channel:    cam.Channel,
		StreamType: streamType,
	})
	if err != nil {
		return RecoverStreamSessionResult{}, err
	}
	if !accepted {
		if message == "" {
			message = "not_accepted"
		}
		return RecoverStreamSessionResult{Session: session, Message: message}, nil
	}
	stopProducerOnFailure := message != "already_started"

	if recoveredStreamID == "" {
		recoveredStreamID = defaultLiveStreamID(session.DvrID, session.CameraID)
	}
	if recoveredStreamID != session.StreamID {
		updatedSession, renewErr := u.LiveStreamSessions.RenewLiveStreamSession(ctx, rctx, session.ID, &recoveredStreamID, u.LiveStreamSessionTTLSeconds)
		if renewErr != nil {
			u.compensateFailedLiveRecover(ctx, rctx, session, previousSession, cam, stopProducerOnFailure, "renew_failed_after_recover", renewErr)
			return RecoverStreamSessionResult{}, renewErr
		}
		session = updatedSession
	}
	updatedSession, updateErr := u.persistLiveSessionStreamState(ctx, rctx, session.ID, streamType, streamType, "recover")
	if updateErr != nil {
		u.compensateFailedLiveRecover(ctx, rctx, session, previousSession, cam, stopProducerOnFailure, "persist_failed_after_recover", updateErr)
		return RecoverStreamSessionResult{}, updateErr
	}
	session = mergeLiveStreamSessionState(session, updatedSession)
	u.setLiveStreamEffectiveType(session, streamType)

	return RecoverStreamSessionResult{
		Session:   session,
		Recovered: true,
		Message:   "recovered",
	}, nil
}

func (u Usecase) compensateFailedLiveRecover(ctx context.Context, rctx requestcontext.RequestContext, session, previousSession livestreamsessionentity.LiveStreamSession, cam camera.Camera, stopProducer bool, reason string, cause error) {
	compCtx, compCancel := u.liveStreamCompensationContext(ctx)
	defer compCancel()

	if previousSession.StreamID != "" && session.StreamID != previousSession.StreamID {
		restored, err := u.LiveStreamSessions.RenewLiveStreamSession(compCtx, rctx, session.ID, &previousSession.StreamID, u.LiveStreamSessionTTLSeconds)
		if err != nil {
			slog.Warn(
				"failed to restore live stream session stream_id after recover failure",
				"camera_id", session.CameraID,
				"dvr_id", session.DvrID,
				"session_id", session.ID,
				"reason", reason,
				"cause", cause,
				"error", err,
			)
		} else {
			session = mergeLiveStreamSessionState(session, restored)
		}
	}

	restoreStreamType := normalizeSessionStreamType(previousSession, cam.StreamType)
	if restoreStreamType == camera.StreamTypeMain || restoreStreamType == camera.StreamTypeSub {
		restored, err := u.persistLiveSessionStreamState(compCtx, rctx, session.ID, restoreStreamType, restoreStreamType, "recover_rollback")
		if err != nil {
			slog.Warn(
				"failed to restore live stream session state after recover failure",
				"camera_id", session.CameraID,
				"dvr_id", session.DvrID,
				"session_id", session.ID,
				"stream_type", string(restoreStreamType),
				"reason", reason,
				"cause", cause,
				"error", err,
			)
		} else {
			session = mergeLiveStreamSessionState(session, restored)
			u.setLiveStreamEffectiveType(session, restoreStreamType)
		}
	}

	if !stopProducer || cam.ContinuousStreamEnabled {
		return
	}
	activeSessions, err := u.LiveStreamSessions.CountActiveLiveStreamSessionsByCamera(compCtx, rctx, cam.ID)
	if err != nil {
		slog.Warn(
			"failed to count active sessions after recover failure",
			"camera_id", cam.ID,
			"dvr_id", session.DvrID,
			"session_id", session.ID,
			"reason", reason,
			"cause", cause,
			"error", err,
		)
		return
	}
	if activeSessions > 1 {
		return
	}

	stopped, message, err := u.Engine.StopLive(compCtx, rctx, interfaces.StopLiveInput{
		DvrID:    session.DvrID,
		CameraID: cam.ID,
	})
	if err != nil || !stopped {
		slog.Warn(
			"failed to stop live producer after recover failure",
			"camera_id", cam.ID,
			"dvr_id", session.DvrID,
			"session_id", session.ID,
			"reason", reason,
			"message", message,
			"cause", cause,
			"error", err,
		)
	}
}
