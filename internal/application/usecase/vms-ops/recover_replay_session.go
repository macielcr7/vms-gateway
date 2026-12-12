package vmsops

import (
	"context"
	"strings"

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
	if u.ReplaySessions == nil || u.Cameras == nil || u.Dvrs == nil || u.Engine == nil {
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

	if err := u.ReplaySessions.ResetReplaySessionForRecover(ctx, rctx, source.ID); err != nil {
		return RecoverReplaySessionResult{}, err
	}

	accepted, message, _, err := u.Engine.DownloadReplay(ctx, rctx, interfaces.DownloadReplayInput{
		Dvr:             toEngineDvrRuntime(dvr),
		CameraID:        cam.ID,
		Channel:         cam.Channel,
		StreamType:      cam.StreamType,
		Start:           source.StartTime.UTC(),
		End:             source.EndTime.UTC(),
		FilePath:        source.FilePath,
		ReplaySessionID: source.ID,
	})
	if err != nil || !accepted {
		failMsg := message
		if err != nil {
			failMsg = err.Error()
		}
		if failMsg == "" {
			failMsg = "replay_recover_not_accepted"
		}
		_ = u.ReplaySessions.UpdateReplaySessionStatus(context.Background(), rctx, source.ID, "failed", failMsg, "")
		return RecoverReplaySessionResult{
			SourceSession: sourceSnapshot,
			ReplaySession: source,
			Message:       failMsg,
		}, nil
	}

	_ = u.ReplaySessions.UpdateReplaySessionStatus(context.Background(), rctx, source.ID, "downloading", "", "")
	source.Status = "downloading"
	source.ConversionStatus = "pending"
	source.Mp4FilePath = ""
	return RecoverReplaySessionResult{
		SourceSession: sourceSnapshot,
		ReplaySession: source,
		Recovered:     true,
		Message:       "recovered",
	}, nil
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
