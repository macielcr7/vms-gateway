package vmsops

import (
	"context"
	"log/slog"
	"sync"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
)

func (u Usecase) StartStreams(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64, cameraIDs []uint64) (map[uint64]CameraOperationResult, error) {
	if u.Dvrs == nil || u.Cameras == nil || u.Engine == nil || u.LiveStreamSessions == nil {
		return nil, interfaces.ErrUnavailable
	}
	if err := validateBatchSize(len(cameraIDs)); err != nil {
		return nil, err
	}
	cameraIDs = uniqueIDs(cameraIDs)

	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()
	releasePreflight, err := u.batchAdmission().acquireStart(ctx, dvrID)
	if err != nil {
		return nil, err
	}
	defer func() {
		if releasePreflight != nil {
			releasePreflight()
		}
	}()

	dvr, err := u.Dvrs.GetDvrRuntime(ctx, rctx, dvrID)
	if err != nil {
		return nil, err
	}
	out := map[uint64]CameraOperationResult{}
	if dvr.Status == dvrentity.DvrStatusOffline {
		u.emitDvrOfflineAlert(ctx, rctx, dvr.ID, "start_streams")
		for _, camID := range cameraIDs {
			out[camID] = CameraOperationResult{Status: "skipped", Message: "dvr_offline"}
		}
		return out, nil
	}
	dvrRuntime := toEngineDvrRuntime(dvr)

	cams, err := u.Cameras.ListCamerasByDvr(ctx, rctx, dvrID)
	if err != nil {
		return nil, err
	}
	releasePreflight()
	releasePreflight = nil
	camByID := map[uint64]camera.Camera{}
	for _, c := range cams {
		camByID[c.ID] = c
	}
	liveStartTimeout := u.LiveStartTimeout
	if liveStartTimeout <= 0 {
		liveStartTimeout = u.PerCameraTimeout
	}

	startableCameras := make([]camera.Camera, 0, len(cameraIDs))
	for _, camID := range cameraIDs {
		cam, ok := camByID[camID]
		if !ok {
			out[camID] = CameraOperationResult{Status: "skipped", Message: "camera_not_in_dvr"}
			continue
		}
		if cam.Status == camera.CameraStatusOffline {
			u.emitCameraOfflineAlert(ctx, rctx, cam.ID, "start_streams")
			out[camID] = CameraOperationResult{Status: "skipped", Message: "camera_offline"}
			continue
		}
		if cam.Status != camera.CameraStatusActive {
			out[camID] = CameraOperationResult{Status: "skipped", Message: "camera_inactive"}
			continue
		}
		if !cam.StreamingEnabled {
			out[camID] = CameraOperationResult{Status: "skipped", Message: "streaming_disabled"}
			continue
		}
		startableCameras = append(startableCameras, cam)
	}

	if len(startableCameras) == 0 {
		return out, nil
	}

	if router, ok := u.Engine.(interfaces.LiveBatchRouter); ok {
		u.Engine = router.RouteLiveBatch(dvrID)
	}
	release, err := u.batchAdmission().acquireStart(ctx, dvrID)
	if err != nil {
		return nil, err
	}
	ok, check, err := u.Engine.EnsureDvrSession(ctx, rctx, interfaces.EnsureDvrSessionInput{Dvr: dvrRuntime})
	release()
	if err != nil {
		return nil, err
	}
	if !ok {
		message := check.Message
		if message == "" {
			message = "dvr_session_unavailable"
		}
		for _, cam := range startableCameras {
			out[cam.ID] = CameraOperationResult{Status: "error", Message: message}
		}
		return out, nil
	}

	var mu sync.Mutex
	runBatch(startableCameras, u.BatchWorkers, func(cam camera.Camera) {
		release, err := u.batchAdmission().acquireStart(ctx, dvrID)
		if err != nil {
			mu.Lock()
			out[cam.ID] = CameraOperationResult{Status: "error", Message: err.Error()}
			mu.Unlock()
			return
		}
		defer release()

		cameraCtx, cameraCancel := context.WithTimeout(ctx, liveStartTimeout)
		defer cameraCancel()

		expectedStreamID := defaultLiveStreamID(dvrID, cam.ID)
		activeSessionsBeforeCreate, err := u.LiveStreamSessions.CountActiveLiveStreamSessionsByCamera(cameraCtx, rctx, cam.ID)
		if err != nil {
			mu.Lock()
			out[cam.ID] = CameraOperationResult{Status: "error", Message: err.Error()}
			mu.Unlock()
			return
		}
		effectiveStreamType := cam.StreamType
		if activeSessionsBeforeCreate > 0 {
			activeStreamType, found, err := u.activeEffectiveStreamTypeForCamera(cameraCtx, rctx, cam)
			if err != nil {
				mu.Lock()
				out[cam.ID] = CameraOperationResult{Status: "error", Message: err.Error()}
				mu.Unlock()
				return
			}
			if found {
				effectiveStreamType = activeStreamType
			}
		}

		session, err := u.LiveStreamSessions.CreateLiveStreamSession(cameraCtx, rctx, dvrID, cam.ID, rctx.UserID, expectedStreamID, u.LiveStreamSessionTTLSeconds)
		if err != nil {
			mu.Lock()
			out[cam.ID] = CameraOperationResult{Status: "error", Message: err.Error()}
			mu.Unlock()
			return
		}

		if activeSessionsBeforeCreate > 0 {
			// Confirm every join at the engine. A concurrent conditional stop reserves
			// the same camera, so a join cannot report success behind a stale stop.
			accepted, message, streamID, startErr := u.startLiveForSession(cameraCtx, rctx, interfaces.StartLiveInput{
				Dvr: dvrRuntime, CameraID: cam.ID, Channel: cam.Channel, StreamType: effectiveStreamType,
			}, session.ID)
			if startErr != nil || !accepted {
				u.cleanupFailedFreshLiveStart(cameraCtx, rctx, session.ID, dvrID, cam.ID, false)
				if startErr != nil {
					message = startErr.Error()
				}
				if message == "" {
					message = "not_accepted"
				}
				mu.Lock()
				out[cam.ID] = CameraOperationResult{Status: "error", Message: message}
				mu.Unlock()
				return
			}
			if streamID != "" && streamID != session.StreamID {
				updated, renewErr := u.LiveStreamSessions.RenewLiveStreamSession(cameraCtx, rctx, session.ID, &streamID, u.LiveStreamSessionTTLSeconds)
				if renewErr != nil {
					u.cleanupFailedFreshLiveStart(cameraCtx, rctx, session.ID, dvrID, cam.ID, false)
					mu.Lock()
					out[cam.ID] = CameraOperationResult{Status: "error", Message: renewErr.Error()}
					mu.Unlock()
					return
				}
				session = updated
			}
			updatedSession, updateErr := u.persistLiveSessionStreamState(cameraCtx, rctx, session.ID, effectiveStreamType, effectiveStreamType, "join_active")
			if updateErr != nil {
				u.cleanupFailedFreshLiveStart(cameraCtx, rctx, session.ID, dvrID, cam.ID, false)
				mu.Lock()
				out[cam.ID] = CameraOperationResult{Status: "error", Message: updateErr.Error()}
				mu.Unlock()
				return
			}
			session = mergeLiveStreamSessionState(session, updatedSession)
			u.setLiveStreamEffectiveType(session, effectiveStreamType)
			mu.Lock()
			out[cam.ID] = CameraOperationResult{Status: "started", StreamID: session.StreamID, SessionID: session.ID, EffectiveStreamType: effectiveStreamType}
			mu.Unlock()
			return
		}

		accepted, msg, streamID, err := u.startLiveForSession(cameraCtx, rctx, interfaces.StartLiveInput{
			Dvr:        dvrRuntime,
			CameraID:   cam.ID,
			Channel:    cam.Channel,
			StreamType: cam.StreamType,
		}, session.ID)
		res := CameraOperationResult{}
		if err != nil {
			u.cleanupFailedFreshLiveStart(cameraCtx, rctx, session.ID, dvrID, cam.ID, false)
			res = CameraOperationResult{Status: "error", Message: err.Error()}
		} else if !accepted {
			u.cleanupFailedFreshLiveStart(cameraCtx, rctx, session.ID, dvrID, cam.ID, false)
			if msg == "" {
				msg = "not_accepted"
			}
			res = CameraOperationResult{Status: "error", Message: msg}
		} else {
			if streamID == "" {
				streamID = expectedStreamID
			}
			if streamID != session.StreamID {
				updatedSession, renewErr := u.LiveStreamSessions.RenewLiveStreamSession(cameraCtx, rctx, session.ID, &streamID, u.LiveStreamSessionTTLSeconds)
				if renewErr != nil {
					u.cleanupFailedFreshLiveStart(cameraCtx, rctx, session.ID, dvrID, cam.ID, !cam.ContinuousStreamEnabled)
					res = CameraOperationResult{Status: "error", Message: renewErr.Error()}
				} else {
					session = updatedSession
				}
			}
			if res.Status == "" {
				updatedSession, updateErr := u.persistLiveSessionStreamState(cameraCtx, rctx, session.ID, cam.StreamType, cam.StreamType, "start")
				if updateErr != nil {
					u.cleanupFailedFreshLiveStart(cameraCtx, rctx, session.ID, dvrID, cam.ID, !cam.ContinuousStreamEnabled)
					res = CameraOperationResult{Status: "error", Message: updateErr.Error()}
				} else {
					session = mergeLiveStreamSessionState(session, updatedSession)
					effectiveStreamType := normalizeSessionStreamType(session, cam.StreamType)
					u.setLiveStreamEffectiveType(session, effectiveStreamType)
					res = CameraOperationResult{Status: "started", StreamID: streamID, SessionID: session.ID, EffectiveStreamType: effectiveStreamType}
				}
			}
		}

		mu.Lock()
		out[cam.ID] = res
		mu.Unlock()
	})
	return out, nil
}

func (u Usecase) startLiveForSession(ctx context.Context, rctx requestcontext.RequestContext, input interfaces.StartLiveInput, sessionID uint64) (bool, string, string, error) {
	if u.PauseLiveStreamReconciliation {
		return u.Engine.StartLive(ctx, rctx, input)
	}
	starter, ok := u.Engine.(interfaces.SessionLiveStarter)
	if !ok {
		return false, "", "", interfaces.ErrUnavailable
	}
	return starter.StartLiveForSession(ctx, rctx, input, sessionID)
}

func (u Usecase) cleanupFailedFreshLiveStart(ctx context.Context, rctx requestcontext.RequestContext, sessionID, dvrID, cameraID uint64, stopProducer bool) {
	compCtx, compCancel := u.liveStreamCompensationContext(ctx)
	defer compCancel()

	if sessionID != 0 {
		expirer, ok := u.LiveStreamSessions.(interface {
			ExpireLiveStreamSession(context.Context, requestcontext.RequestContext, uint64) (livestreamsessionentity.DeleteResult, error)
		})
		if !ok {
			slog.Error("live start compensation cannot retain retry marker", "session_id", sessionID)
			return
		}
		if _, err := expirer.ExpireLiveStreamSession(compCtx, rctx, sessionID); err != nil {
			slog.Error("live start compensation failed to expire session", "session_id", sessionID, "error", err)
			return
		}
	}
	if !stopProducer || u.PauseLiveStreamReconciliation {
		return
	}
	activeSessions, err := u.LiveStreamSessions.CountActiveLiveStreamSessionsByCamera(compCtx, rctx, cameraID)
	if err != nil {
		slog.Warn(
			"failed to count active sessions after failed live start cleanup",
			"camera_id", cameraID,
			"dvr_id", dvrID,
			"session_id", sessionID,
			"error", err,
		)
		return
	}
	if activeSessions > 0 {
		return
	}
	stopper, ok := u.Engine.(interfaces.IdleLiveStopper)
	if !ok {
		slog.Warn("conditional live stop unavailable during compensation", "camera_id", cameraID)
		return
	}
	stopped, _, err := stopper.StopLiveIfIdle(compCtx, rctx, interfaces.StopLiveInput{
		DvrID:    dvrID,
		CameraID: cameraID,
	})
	if err != nil {
		slog.Warn("conditional live stop failed during compensation", "camera_id", cameraID, "error", err)
		return
	}
	if stopped && sessionID != 0 {
		if repo, ok := u.LiveStreamSessions.(expiredSessionRepository); ok {
			if _, err := repo.DeleteExpiredLiveStreamSession(compCtx, rctx, sessionID); err != nil {
				slog.Warn("live compensation marker deletion failed", "session_id", sessionID, "error", err)
			}
		}
	}
}
