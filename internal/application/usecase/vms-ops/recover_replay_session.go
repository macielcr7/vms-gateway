package vmsops

import (
	"context"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	replaysessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	replaysessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
)

type RecoverReplaySessionResult struct {
	SourceSession replaysessionentity.ReplaySession
	ReplaySession replaysessionentity.ReplaySession
	Recovered     bool
	Message       string
}

func (u Usecase) RecoverReplaySession(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID uint64) (RecoverReplaySessionResult, error) {
	captures, ok := u.ReplaySessions.(replaysessionrepo.CaptureRepository)
	if !ok || u.Cameras == nil || u.Dvrs == nil || u.Engine == nil {
		return RecoverReplaySessionResult{}, interfaces.ErrUnavailable
	}
	if replaySessionID == 0 {
		return RecoverReplaySessionResult{}, interfaces.ErrInvalidArgument
	}

	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()

	source, err := u.ReplaySessions.GetReplaySession(ctx, rctx, replaySessionID)
	if err != nil {
		return RecoverReplaySessionResult{}, err
	}
	sourceSnapshot := source
	if source.Status == "completed" {
		return RecoverReplaySessionResult{SourceSession: sourceSnapshot, Message: "already_completed"}, nil
	}
	if source.Status == "downloading" {
		return RecoverReplaySessionResult{SourceSession: sourceSnapshot, Message: "already_downloading"}, nil
	}
	if equivalent, found, err := u.findEquivalentCompletedReplaySession(ctx, rctx, source); err != nil {
		return RecoverReplaySessionResult{}, err
	} else if found {
		return RecoverReplaySessionResult{
			SourceSession: sourceSnapshot,
			ReplaySession: equivalent,
			Message:       "already_recovered",
		}, nil
	}

	cam, err := u.Cameras.GetCamera(ctx, rctx, source.CameraID)
	if err != nil {
		return RecoverReplaySessionResult{}, err
	}
	if cam.DvrID != source.DvrID {
		return RecoverReplaySessionResult{SourceSession: source, Message: "camera_not_in_dvr"}, nil
	}
	if cam.Status == camera.CameraStatusOffline {
		u.emitCameraOfflineAlert(ctx, rctx, cam.ID, "recover_replay_session")
		return RecoverReplaySessionResult{SourceSession: sourceSnapshot, Message: "camera_offline"}, nil
	}
	if cam.Status != camera.CameraStatusActive {
		return RecoverReplaySessionResult{SourceSession: sourceSnapshot, Message: "camera_inactive"}, nil
	}
	if !cam.RecordingEnabled {
		return RecoverReplaySessionResult{SourceSession: sourceSnapshot, Message: "recording_disabled"}, nil
	}

	dvr, err := u.Dvrs.GetDvrRuntime(ctx, rctx, source.DvrID)
	if err != nil {
		return RecoverReplaySessionResult{}, err
	}
	if dvr.Status == dvrentity.DvrStatusOffline {
		u.emitDvrOfflineAlert(ctx, rctx, dvr.ID, "recover_replay_session")
		return RecoverReplaySessionResult{SourceSession: sourceSnapshot, Message: "dvr_offline"}, nil
	}
	if dvr.Status != dvrentity.DvrStatusActive {
		return RecoverReplaySessionResult{SourceSession: sourceSnapshot, Message: "dvr_inactive"}, nil
	}

	// The dispatch deadline must fit within the Database's 30 second start lease.
	startCtx, cancelStart := context.WithTimeout(ctx, 20*time.Second)
	defer cancelStart()
	attempt, reserved, err := captures.ReserveReplayRecovery(startCtx, rctx, source.ID, source.CaptureGeneration)
	if err != nil {
		return RecoverReplaySessionResult{}, err
	}
	out := RecoverReplaySessionResult{SourceSession: sourceSnapshot, ReplaySession: attempt}
	if !reserved {
		switch attempt.Status {
		case "completed":
			out.Message = "already_completed"
		case "downloading":
			out.Message = "already_downloading"
		default:
			out.Message = "recovery_in_progress"
		}
		return out, nil
	}

	accepted, message, _, err := u.Engine.DownloadReplay(startCtx, rctx, interfaces.DownloadReplayInput{
		Dvr:               toEngineDvrRuntime(dvr),
		CameraID:          cam.ID,
		Channel:           cam.Channel,
		StreamType:        cam.StreamType,
		Start:             source.StartTime.UTC(),
		End:               source.EndTime.UTC(),
		FilePath:          attempt.FilePath,
		ReplaySessionID:   attempt.ID,
		CaptureGeneration: attempt.CaptureGeneration,
	})
	if err != nil {
		// Leave an ambiguous dispatch pending so the Engine's callback can settle it.
		out.Message = err.Error()
		return out, nil
	}

	next := "downloading"
	if !accepted {
		next = "failed"
		if message == "" {
			message = "replay_recover_not_accepted"
		}
	}
	writeCtx, cancelWrite := u.statusWriteContext(startCtx)
	defer cancelWrite()
	var result replaysessionrepo.CaptureResult
	err = retryStatusWrite(writeCtx, func() error {
		var writeErr error
		result, writeErr = captures.UpdateReplayCapture(writeCtx, rctx, attempt.ID, attempt.CaptureGeneration, next, message, "")
		return writeErr
	})
	if err != nil {
		return RecoverReplaySessionResult{}, err
	}
	if result.Accepted {
		out.ReplaySession.Status = next
	} else {
		// A terminal callback can commit while the start result is still in flight.
		out.ReplaySession, err = u.ReplaySessions.GetReplaySession(writeCtx, rctx, attempt.ID)
		if err != nil {
			return RecoverReplaySessionResult{}, err
		}
	}
	out.Recovered = accepted && out.ReplaySession.CaptureGeneration == attempt.CaptureGeneration &&
		out.ReplaySession.Status != "failed"
	out.Message = message
	if out.Recovered {
		out.Message = "recovered"
	} else if out.Message == "" {
		out.Message = "recovery_in_progress"
	}

	return out, nil
}

func (u Usecase) findEquivalentCompletedReplaySession(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	source replaysessionentity.ReplaySession,
) (replaysessionentity.ReplaySession, bool, error) {
	const perPage uint32 = 100

	for page := uint32(1); ; page++ {
		items, meta, err := u.ReplaySessions.ListReplaySessions(ctx, rctx, pagination.Pagination{
			Page:    page,
			PerPage: perPage,
			Sort:    "start_time",
			Order:   "desc",
		}, replaysessionrepo.ListFilter{
			DvrID:    source.DvrID,
			CameraID: source.CameraID,
			Status:   "completed",
		})
		if err != nil {
			return replaysessionentity.ReplaySession{}, false, err
		}

		for _, item := range items {
			if item.ID == source.ID {
				continue
			}
			if !item.StartTime.UTC().Equal(source.StartTime.UTC()) || !item.EndTime.UTC().Equal(source.EndTime.UTC()) {
				continue
			}
			if !replaySessionHasPlayableAsset(item) {
				continue
			}
			return item, true, nil
		}

		if len(items) == 0 || len(items) < int(perPage) {
			return replaysessionentity.ReplaySession{}, false, nil
		}
		if meta.Total > 0 && uint64(page)*uint64(perPage) >= meta.Total {
			return replaysessionentity.ReplaySession{}, false, nil
		}
	}
}

func replaySessionHasPlayableAsset(item replaysessionentity.ReplaySession) bool {
	if strings.TrimSpace(item.Mp4FilePath) != "" {
		return true
	}
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(item.FilePath)), ".mp4")
}
