package vmsops

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
)

func (u Usecase) StartStreams(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64, cameraIDs []uint64) (map[uint64]CameraOperationResult, error) {
	return u.StartStreamsWithPreference(ctx, rctx, dvrID, cameraIDs, "")
}

// StartStreamsWithPreference applies the requested live profile only to fresh,
// non-continuous producers. Joins always reuse the active camera profile.
func (u Usecase) StartStreamsWithPreference(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64, cameraIDs []uint64, preferred camera.StreamType) (map[uint64]CameraOperationResult, error) {
	if preferred != "" && normalizeRequestedLiveStreamType(preferred) == "" {
		return nil, interfaces.ErrInvalidArgument
	}
	if u.Dvrs == nil || u.Cameras == nil || u.Engine == nil || u.LiveStreamSessions == nil {
		return nil, interfaces.ErrUnavailable
	}
	if err := validateBatchSize(len(cameraIDs)); err != nil {
		return nil, err
	}
	cameraIDs = uniqueIDs(cameraIDs)

	callerCtx := ctx
	batchStarted := time.Now()
	batchTimeout := u.GlobalTimeout
	if batchTimeout <= 0 {
		batchTimeout = 30 * time.Second
	}
	ctx = withTimeout(ctx, batchTimeout)
	defer func() { cancelTimeout(ctx) }()
	releasePreflight, err := u.batchAdmission().acquireStart(ctx, dvrID)
	if err != nil {
		logLiveStartInterruption(callerCtx, ctx, ctx, dvrID, 0, "preflight_admission", batchStarted, err)
		return nil, err
	}
	defer func() {
		if releasePreflight != nil {
			releasePreflight()
		}
	}()

	stageStarted := time.Now()
	dvr, err := u.Dvrs.GetDvrRuntime(ctx, rctx, dvrID)
	if err != nil {
		logLiveStartInterruption(callerCtx, ctx, ctx, dvrID, 0, "get_dvr", stageStarted, err)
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

	stageStarted = time.Now()
	cams, err := u.Cameras.ListCamerasByDvr(ctx, rctx, dvrID)
	if err != nil {
		logLiveStartInterruption(callerCtx, ctx, ctx, dvrID, 0, "list_cameras", stageStarted, err)
		return nil, err
	}
	releasePreflight()
	releasePreflight = nil
	camByID := map[uint64]camera.Camera{}
	for _, c := range cams {
		camByID[c.ID] = c
	}
	perCameraTimeout := u.PerCameraTimeout
	if perCameraTimeout <= 0 {
		perCameraTimeout = 10 * time.Second
	}
	liveStartTimeout := u.LiveStartTimeout
	if liveStartTimeout <= 0 {
		liveStartTimeout = perCameraTimeout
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
	stageStarted = time.Now()
	release, err := u.batchAdmission().acquireStart(ctx, dvrID)
	if err != nil {
		logLiveStartInterruption(callerCtx, ctx, ctx, dvrID, 0, "ensure_admission", stageStarted, err)
		return nil, err
	}
	stageStarted = time.Now()
	ok, check, err := u.Engine.EnsureDvrSession(ctx, rctx, interfaces.EnsureDvrSessionInput{Dvr: dvrRuntime})
	release()
	if err != nil {
		logLiveStartInterruption(callerCtx, ctx, ctx, dvrID, 0, "ensure_dvr", stageStarted, err)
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
		setError := func(stageCtx context.Context, stage string, started time.Time, err error) {
			logLiveStartInterruption(callerCtx, ctx, stageCtx, dvrID, cam.ID, stage, started, err)
			mu.Lock()
			out[cam.ID] = CameraOperationResult{Status: "error", Message: err.Error()}
			mu.Unlock()
		}
		stageStarted := time.Now()
		release, err := u.batchAdmission().acquireStart(ctx, dvrID)
		if err != nil {
			setError(ctx, "camera_admission", stageStarted, err)
			return
		}
		defer release()

		prepCtx, prepCancel := context.WithTimeout(ctx, perCameraTimeout)
		defer prepCancel()

		expectedStreamID := defaultLiveStreamID(dvrID, cam.ID)
		stageStarted = time.Now()
		activeSessionsBeforeCreate, err := u.LiveStreamSessions.CountActiveLiveStreamSessionsByCamera(prepCtx, rctx, cam.ID)
		if err != nil {
			setError(prepCtx, "count_sessions", stageStarted, err)
			return
		}
		effectiveStreamType := cam.StreamType
		if activeSessionsBeforeCreate > 0 {
			stageStarted = time.Now()
			activeStreamType, found, err := u.activeEffectiveStreamTypeForCamera(prepCtx, rctx, cam)
			if err != nil {
				setError(prepCtx, "load_session_state", stageStarted, err)
				return
			}
			if found {
				effectiveStreamType = activeStreamType
			}
		}

		stageStarted = time.Now()
		session, err := u.LiveStreamSessions.CreateLiveStreamSession(prepCtx, rctx, dvrID, cam.ID, rctx.UserID, expectedStreamID, u.LiveStreamSessionTTLSeconds)
		if err != nil {
			setError(prepCtx, "create_session", stageStarted, err)
			return
		}
		if err := prepCtx.Err(); err != nil {
			setError(prepCtx, "create_session", stageStarted, err)
			u.cleanupFailedFreshLiveStart(prepCtx, rctx, session.ID, dvrID, cam.ID, false)
			return
		}
		prepCancel()

		// Creation and engine startup have separate budgets, both bounded by the batch.
		startCtx, startCancel := context.WithTimeout(ctx, liveStartTimeout)
		defer startCancel()
		if err := startCtx.Err(); err != nil {
			setError(startCtx, "start_live", time.Now(), err)
			u.cleanupFailedFreshLiveStart(startCtx, rctx, session.ID, dvrID, cam.ID, false)
			return
		}

		if activeSessionsBeforeCreate > 0 {
			// Confirm every join at the engine. A concurrent conditional stop reserves
			// the same camera, so a join cannot report success behind a stale stop.
			stageStarted = time.Now()
			accepted, message, streamID, startErr := u.startLiveForSession(startCtx, rctx, interfaces.StartLiveInput{
				Dvr: dvrRuntime, CameraID: cam.ID, Channel: cam.Channel, StreamType: effectiveStreamType,
			}, session.ID)
			if startErr == nil && startCtx.Err() != nil {
				startErr = startCtx.Err()
			}
			if startErr != nil || !accepted {
				logLiveStartInterruption(callerCtx, ctx, startCtx, dvrID, cam.ID, "start_live", stageStarted, startErr)
				u.cleanupFailedFreshLiveStart(startCtx, rctx, session.ID, dvrID, cam.ID, false)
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
			startCancel()
			persistCtx, persistCancel := context.WithTimeout(ctx, perCameraTimeout)
			defer persistCancel()
			if streamID != "" && streamID != session.StreamID {
				stageStarted = time.Now()
				updated, renewErr := u.LiveStreamSessions.RenewLiveStreamSession(persistCtx, rctx, session.ID, &streamID, u.LiveStreamSessionTTLSeconds)
				if renewErr != nil {
					setError(persistCtx, "renew_session", stageStarted, renewErr)
					u.cleanupFailedFreshLiveStart(persistCtx, rctx, session.ID, dvrID, cam.ID, false)
					return
				}
				session = updated
			}
			stageStarted = time.Now()
			updatedSession, updateErr := u.persistLiveSessionStreamState(persistCtx, rctx, session.ID, effectiveStreamType, effectiveStreamType, "join_active")
			if updateErr == nil && persistCtx.Err() != nil {
				updateErr = persistCtx.Err()
			}
			if updateErr != nil {
				setError(persistCtx, "persist_session", stageStarted, updateErr)
				u.cleanupFailedFreshLiveStart(persistCtx, rctx, session.ID, dvrID, cam.ID, false)
				return
			}
			session = mergeLiveStreamSessionState(session, updatedSession)
			u.setLiveStreamEffectiveType(session, effectiveStreamType)
			mu.Lock()
			out[cam.ID] = CameraOperationResult{Status: "started", StreamID: session.StreamID, SessionID: session.ID, EffectiveStreamType: effectiveStreamType}
			mu.Unlock()
			return
		}

		requested := cam.StreamType
		if preferred != "" && !cam.ContinuousStreamEnabled {
			requested = preferred
		}
		input := interfaces.StartLiveInput{
			Dvr:        dvrRuntime,
			CameraID:   cam.ID,
			Channel:    cam.Channel,
			StreamType: requested,
		}
		reason := "start"
		stageStarted = time.Now()
		accepted, msg, streamID, err := u.startLiveForSession(startCtx, rctx, input, session.ID)
		// Retry a rejected profile on the same session and within the same deadline.
		// A transport error has an uncertain outcome and must not start a second producer.
		if err == nil && !accepted && requested != cam.StreamType && startCtx.Err() == nil && canFallbackLiveProfile(msg) {
			input.StreamType = cam.StreamType
			reason = "fallback_start_failed"
			accepted, msg, streamID, err = u.startLiveForSession(startCtx, rctx, input, session.ID)
		}
		if err == nil && startCtx.Err() != nil {
			err = startCtx.Err()
		}
		res := CameraOperationResult{}
		if err != nil {
			logLiveStartInterruption(callerCtx, ctx, startCtx, dvrID, cam.ID, "start_live", stageStarted, err)
			u.cleanupFailedFreshLiveStart(startCtx, rctx, session.ID, dvrID, cam.ID, accepted && !cam.ContinuousStreamEnabled)
			res = CameraOperationResult{Status: "error", Message: err.Error()}
		} else if !accepted {
			u.cleanupFailedFreshLiveStart(startCtx, rctx, session.ID, dvrID, cam.ID, false)
			if msg == "" {
				msg = "not_accepted"
			}
			res = CameraOperationResult{Status: "error", Message: msg}
		} else {
			startCancel()
			persistCtx, persistCancel := context.WithTimeout(ctx, perCameraTimeout)
			defer persistCancel()
			if streamID == "" {
				streamID = expectedStreamID
			}
			if streamID != session.StreamID {
				stageStarted = time.Now()
				updatedSession, renewErr := u.LiveStreamSessions.RenewLiveStreamSession(persistCtx, rctx, session.ID, &streamID, u.LiveStreamSessionTTLSeconds)
				if renewErr != nil {
					logLiveStartInterruption(callerCtx, ctx, persistCtx, dvrID, cam.ID, "renew_session", stageStarted, renewErr)
					u.cleanupFailedFreshLiveStart(persistCtx, rctx, session.ID, dvrID, cam.ID, !cam.ContinuousStreamEnabled)
					res = CameraOperationResult{Status: "error", Message: renewErr.Error()}
				} else {
					session = updatedSession
				}
			}
			if res.Status == "" {
				stageStarted = time.Now()
				updatedSession, updateErr := u.persistLiveSessionStreamState(persistCtx, rctx, session.ID, requested, input.StreamType, reason)
				if updateErr == nil && persistCtx.Err() != nil {
					updateErr = persistCtx.Err()
				}
				if updateErr != nil {
					logLiveStartInterruption(callerCtx, ctx, persistCtx, dvrID, cam.ID, "persist_session", stageStarted, updateErr)
					u.cleanupFailedFreshLiveStart(persistCtx, rctx, session.ID, dvrID, cam.ID, !cam.ContinuousStreamEnabled)
					res = CameraOperationResult{Status: "error", Message: updateErr.Error()}
				} else {
					session = mergeLiveStreamSessionState(session, updatedSession)
					effectiveStreamType := normalizeSessionStreamType(session, input.StreamType)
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

// logLiveStartInterruption records only fixed phase/cause labels and numeric IDs.
func logLiveStartInterruption(caller, batch, phase context.Context, dvrID, cameraID uint64, stage string, started time.Time, err error) {
	var cause string
	switch {
	case errors.Is(caller.Err(), context.DeadlineExceeded):
		cause = "caller_deadline"
	case errors.Is(caller.Err(), context.Canceled):
		cause = "caller_canceled"
	case errors.Is(batch.Err(), context.DeadlineExceeded):
		cause = "batch_deadline"
	case errors.Is(batch.Err(), context.Canceled):
		cause = "batch_canceled"
	case errors.Is(phase.Err(), context.DeadlineExceeded):
		cause = "phase_deadline"
	case errors.Is(phase.Err(), context.Canceled):
		cause = "phase_canceled"
	case errors.Is(err, context.DeadlineExceeded):
		cause = "upstream_deadline"
	case errors.Is(err, context.Canceled):
		cause = "upstream_canceled"
	default:
		return
	}
	slog.Warn("live start interrupted", "stage", stage, "cause", cause,
		"elapsed_ms", time.Since(started).Milliseconds(), "dvr_id", dvrID, "camera_id", cameraID)
}

func canFallbackLiveProfile(message string) bool {
	switch message {
	case "stream_start_failed", "invalid_param", "sdk_error", "camera_stream_conflict", "camera_restart_pending_in_use":
		return true
	default:
		return false
	}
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
