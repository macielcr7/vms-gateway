package vmsops

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
)

type SwitchLiveStreamOutput struct {
	Session             livestreamsessionentity.LiveStreamSession
	RequestedStreamType camera.StreamType
	EffectiveStreamType camera.StreamType
	Switched            bool
	Message             string
}

func (u Usecase) SwitchLiveStream(ctx context.Context, rctx requestcontext.RequestContext, sessionID, cameraID uint64, requestedStreamType camera.StreamType, reason string) (SwitchLiveStreamOutput, error) {
	if u.LiveStreamSessions == nil || u.Cameras == nil || u.Dvrs == nil || u.Engine == nil {
		return SwitchLiveStreamOutput{}, interfaces.ErrUnavailable
	}
	startedAt := time.Now()
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "manual"
	}

	requestedStreamType = normalizeRequestedLiveStreamType(requestedStreamType)
	if requestedStreamType == "" {
		return SwitchLiveStreamOutput{}, interfaces.ErrInvalidArgument
	}

	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()

	session, err := u.LiveStreamSessions.GetLiveStreamSession(ctx, rctx, sessionID)
	if err != nil {
		return SwitchLiveStreamOutput{}, err
	}
	out := SwitchLiveStreamOutput{
		Session:             session,
		RequestedStreamType: requestedStreamType,
		EffectiveStreamType: requestedStreamType,
	}

	if session.CameraID != cameraID {
		out.Message = "session_camera_mismatch"
		return out, interfaces.ErrInvalidArgument
	}

	cam, err := u.Cameras.GetCamera(ctx, rctx, cameraID)
	if err != nil {
		return SwitchLiveStreamOutput{}, err
	}
	if cam.DvrID != session.DvrID {
		out.Message = "camera_not_in_dvr"
		return out, nil
	}
	currentStreamType := normalizeSessionStreamType(session, cam.StreamType)
	out.EffectiveStreamType = currentStreamType
	if requestedStreamType == currentStreamType {
		streamID := session.StreamID
		renewed, renewErr := u.LiveStreamSessions.RenewLiveStreamSession(ctx, rctx, session.ID, &streamID, u.LiveStreamSessionTTLSeconds)
		if renewErr != nil {
			return SwitchLiveStreamOutput{}, renewErr
		}
		session = renewed
		out.Session = session
		out.Message = "already_on_requested_stream"
		u.setLiveStreamEffectiveType(session, currentStreamType)
		u.observeLiveStreamSwitch(reason, currentStreamType, requestedStreamType, out.Message)
		u.logLiveStreamSwitch(session, currentStreamType, requestedStreamType, reason, out.Message, startedAt)
		return out, nil
	}
	if cam.Status == camera.CameraStatusOffline {
		u.emitCameraOfflineAlert(ctx, rctx, cam.ID, "switch_live_stream")
		out.Message = "camera_offline"
		return out, nil
	}
	if cam.Status != camera.CameraStatusActive {
		out.Message = "camera_inactive"
		return out, nil
	}
	if !cam.StreamingEnabled {
		out.Message = "streaming_disabled"
		return out, nil
	}
	if reason == "auto_grid" && cam.ContinuousStreamEnabled {
		out.Message = "blocked_by_continuous_stream"
		return out, nil
	}
	if blocked, err := u.liveStreamSwitchBlockedByRecording(ctx, rctx, cam.ID); err != nil {
		return SwitchLiveStreamOutput{}, err
	} else if blocked {
		out.Message = "blocked_by_recording"
		u.observeLiveStreamSwitch(reason, currentStreamType, requestedStreamType, out.Message)
		u.logLiveStreamSwitch(session, currentStreamType, requestedStreamType, reason, out.Message, startedAt)
		return out, nil
	}

	dvr, err := u.Dvrs.GetDvrRuntime(ctx, rctx, session.DvrID)
	if err != nil {
		return SwitchLiveStreamOutput{}, err
	}
	if dvr.Status == dvrentity.DvrStatusOffline {
		u.emitDvrOfflineAlert(ctx, rctx, dvr.ID, "switch_live_stream")
		out.Message = "dvr_offline"
		return out, nil
	}

	dvrRuntime := toEngineDvrRuntime(dvr)
	ok, check, err := u.Engine.EnsureDvrSession(ctx, rctx, interfaces.EnsureDvrSessionInput{Dvr: dvrRuntime})
	if err != nil {
		return SwitchLiveStreamOutput{}, err
	}
	if !ok {
		out.Message = check.Message
		if out.Message == "" {
			out.Message = "dvr_session_unavailable"
		}
		u.observeLiveStreamSwitch(reason, currentStreamType, requestedStreamType, out.Message)
		u.logLiveStreamSwitch(session, currentStreamType, requestedStreamType, reason, out.Message, startedAt)
		return out, nil
	}

	if reason == "auto_grid" {
		active, err := u.LiveStreamSessions.CountActiveLiveStreamSessionsByCamera(ctx, rctx, cam.ID)
		if err != nil {
			return SwitchLiveStreamOutput{}, err
		}
		if active != 1 {
			out.Message = "blocked_by_shared_stream"
			return out, nil
		}
	}
	accepted, message, streamID, err := u.Engine.StartLive(ctx, rctx, interfaces.StartLiveInput{
		Dvr:        dvrRuntime,
		CameraID:   cam.ID,
		Channel:    cam.Channel,
		StreamType: requestedStreamType,
	})
	if err != nil {
		return SwitchLiveStreamOutput{}, err
	}
	if !accepted {
		if reason == "auto_grid" && ctx.Err() == nil && canFallbackLiveProfile(message) {
			u.rollbackLiveStreamSwitch(ctx, rctx, dvrRuntime, cam, currentStreamType, "fallback_start_failed", nil)
		}
		if message == "" {
			message = "not_accepted"
		}
		out.Message = message
		u.observeLiveStreamSwitch(reason, currentStreamType, requestedStreamType, out.Message)
		u.logLiveStreamSwitch(session, currentStreamType, requestedStreamType, reason, out.Message, startedAt)
		return out, nil
	}

	if streamID == "" {
		streamID = defaultLiveStreamID(session.DvrID, session.CameraID)
	}
	updatedSession, renewErr := u.LiveStreamSessions.RenewLiveStreamSession(ctx, rctx, session.ID, &streamID, u.LiveStreamSessionTTLSeconds)
	if renewErr != nil {
		compCtx, compCancel := u.liveStreamCompensationContext(ctx)
		defer compCancel()
		u.rollbackLiveStreamSwitch(compCtx, rctx, dvrRuntime, cam, currentStreamType, "renew_failed_after_switch", renewErr)
		return SwitchLiveStreamOutput{}, renewErr
	}
	session = updatedSession

	if message == "" {
		message = "switched"
	}
	updatedSession, updateErr := u.updateActiveLiveSessionsStreamState(ctx, rctx, cam.ID, session.ID, requestedStreamType, requestedStreamType, reason)
	if updateErr != nil {
		compCtx, compCancel := u.liveStreamCompensationContext(ctx)
		defer compCancel()
		u.rollbackLiveStreamSwitch(compCtx, rctx, dvrRuntime, cam, currentStreamType, "persist_failed_after_switch", updateErr)
		if _, restoreErr := u.updateActiveLiveSessionsStreamState(compCtx, rctx, cam.ID, session.ID, currentStreamType, currentStreamType, "rollback"); restoreErr != nil {
			slog.Warn(
				"failed to restore live stream session state after switch rollback",
				"camera_id", cam.ID,
				"dvr_id", session.DvrID,
				"session_id", session.ID,
				"stream_type", string(currentStreamType),
				"error", restoreErr,
			)
		}
		return SwitchLiveStreamOutput{}, updateErr
	}
	if updatedSession.ID != 0 {
		session = mergeLiveStreamSessionState(session, updatedSession)
	}
	out.Session = session
	out.EffectiveStreamType = requestedStreamType
	out.Switched = message != "already_started"
	out.Message = message
	u.setLiveStreamEffectiveType(session, requestedStreamType)
	u.observeLiveStreamSwitch(reason, currentStreamType, requestedStreamType, out.Message)
	u.logLiveStreamSwitch(session, currentStreamType, requestedStreamType, reason, out.Message, startedAt)
	return out, nil
}

func (u Usecase) liveStreamSwitchBlockedByRecording(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64) (bool, error) {
	if u.Recordings == nil {
		return false, nil
	}
	items, _, err := u.Recordings.ListRecordings(ctx, rctx, pagination.Pagination{Page: 1, PerPage: 1}, recordingrepo.ListFilter{
		CameraID: cameraID,
		Status:   "processing",
	})
	if err != nil {
		return false, err
	}
	return len(items) > 0, nil
}

func (u Usecase) rollbackLiveStreamSwitch(ctx context.Context, rctx requestcontext.RequestContext, dvr interfaces.DvrRuntime, cam camera.Camera, streamType camera.StreamType, reason string, cause error) {
	if streamType != camera.StreamTypeMain && streamType != camera.StreamTypeSub {
		return
	}
	accepted, message, _, err := u.Engine.StartLive(ctx, rctx, interfaces.StartLiveInput{
		Dvr:        dvr,
		CameraID:   cam.ID,
		Channel:    cam.Channel,
		StreamType: streamType,
	})
	if err != nil || !accepted {
		slog.Warn(
			"failed to rollback live stream switch",
			"camera_id", cam.ID,
			"dvr_id", dvr.ID,
			"stream_type", string(streamType),
			"reason", reason,
			"message", message,
			"cause", cause,
			"error", err,
		)
		return
	}
	slog.Info(
		"live stream switch rollback applied",
		"camera_id", cam.ID,
		"dvr_id", dvr.ID,
		"stream_type", string(streamType),
		"reason", reason,
		"cause", cause,
	)
}

func (u Usecase) logLiveStreamSwitch(session livestreamsessionentity.LiveStreamSession, from, to camera.StreamType, reason, message string, startedAt time.Time) {
	slog.Info(
		"live stream switch evaluated",
		"camera_id", session.CameraID,
		"dvr_id", session.DvrID,
		"session_id", session.ID,
		"from_stream_type", string(from),
		"to_stream_type", string(to),
		"reason", reason,
		"message", message,
		"duration_ms", time.Since(startedAt).Milliseconds(),
	)
}

func normalizeRequestedLiveStreamType(value camera.StreamType) camera.StreamType {
	switch value {
	case camera.StreamTypeMain:
		return camera.StreamTypeMain
	case camera.StreamTypeSub:
		return camera.StreamTypeSub
	default:
		return ""
	}
}
