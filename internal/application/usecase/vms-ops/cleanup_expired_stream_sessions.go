package vmsops

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
)

type CleanupExpiredStreamSessionsOutput struct {
	ExpiredSessions   uint32
	DeletedSessions   uint32
	StoppedCameras    uint32
	DeferredCameras   uint32
	FailedCameras     uint32
	PrunedSessions    uint32
	OldestObservedAge time.Duration
}

type expiredSessionRepository interface {
	DeleteExpiredLiveStreamSession(context.Context, requestcontext.RequestContext, uint64) (livestreamsessionentity.DeleteResult, error)
	DeferExpiredLiveStreamSession(context.Context, requestcontext.RequestContext, uint64) (bool, uint32, error)
}

func (u Usecase) CleanupExpiredStreamSessions(ctx context.Context, rctx requestcontext.RequestContext, limit uint32) (CleanupExpiredStreamSessionsOutput, error) {
	if u.LiveStreamSessions == nil || u.Cameras == nil || u.Engine == nil {
		return CleanupExpiredStreamSessionsOutput{}, interfaces.ErrUnavailable
	}
	if u.PauseLiveStreamReconciliation {
		return CleanupExpiredStreamSessionsOutput{}, nil
	}
	repo, ok := u.LiveStreamSessions.(expiredSessionRepository)
	if !ok {
		return CleanupExpiredStreamSessionsOutput{}, fmt.Errorf("expired live-session operations: %w", interfaces.ErrUnavailable)
	}
	stopper, ok := u.Engine.(interfaces.IdleLiveStopper)
	if !ok {
		return CleanupExpiredStreamSessionsOutput{}, fmt.Errorf("conditional live stop: %w", interfaces.ErrUnavailable)
	}
	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()
	items, err := u.LiveStreamSessions.ListExpiredLiveStreamSessions(ctx, rctx, limit)
	if err != nil {
		return CleanupExpiredStreamSessionsOutput{}, err
	}
	out := CleanupExpiredStreamSessionsOutput{ExpiredSessions: uint32(len(items))}
	now := time.Now().UTC()
	if u.Now != nil {
		now = u.Now().UTC()
	}
	byCamera := make(map[uint64][]livestreamsessionentity.LiveStreamSession)
	var cameras []uint64
	for _, item := range items {
		if _, exists := byCamera[item.CameraID]; !exists {
			cameras = append(cameras, item.CameraID)
		}
		byCamera[item.CameraID] = append(byCamera[item.CameraID], item)
		if !item.ExpiresAt.IsZero() && now.After(item.ExpiresAt) && now.Sub(item.ExpiresAt) > out.OldestObservedAge {
			out.OldestObservedAge = now.Sub(item.ExpiresAt)
		}
	}
	var failures []error
	for _, cameraID := range cameras {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}
		group := byCamera[cameraID]
		deferGroup := func() {
			deferred, pruned, deferErr := repo.DeferExpiredLiveStreamSession(ctx, rctx, group[0].ID)
			out.PrunedSessions += pruned
			if deferred {
				out.DeferredCameras++
			}
			if deferErr != nil {
				failures = append(failures, fmt.Errorf("camera %d defer: %w", cameraID, deferErr))
				slog.Warn("live cleanup deferral failed", "camera_id", cameraID, "error", deferErr)
			}
		}
		cam, cameraErr := u.Cameras.GetCamera(ctx, rctx, cameraID)
		if cameraErr != nil {
			out.FailedCameras++
			failures = append(failures, fmt.Errorf("camera %d lookup: %w", cameraID, cameraErr))
			slog.Warn("live cleanup camera lookup failed", "camera_id", cameraID, "error", cameraErr)
			deferGroup()
			continue
		}
		if !cam.ContinuousStreamEnabled {
			stopped, message, stopErr := stopper.StopLiveIfIdle(ctx, rctx, interfaces.StopLiveInput{DvrID: cam.DvrID, CameraID: cameraID})
			if stopErr != nil || !stopped {
				if stopErr != nil || message != "active_sessions" {
					out.FailedCameras++
					if stopErr == nil {
						stopErr = fmt.Errorf("%s", message)
					}
					failures = append(failures, fmt.Errorf("camera %d stop: %w", cameraID, stopErr))
					slog.Warn("live cleanup conditional stop failed", "camera_id", cameraID, "error", stopErr)
				}
				deferGroup()
				continue
			}
			out.StoppedCameras++
		}
		for _, item := range group {
			deleted, deleteErr := repo.DeleteExpiredLiveStreamSession(ctx, rctx, item.ID)
			if deleteErr != nil && !errors.Is(deleteErr, interfaces.ErrNotFound) {
				failures = append(failures, fmt.Errorf("camera %d session %d delete: %w", cameraID, item.ID, deleteErr))
				slog.Warn("live cleanup expired delete failed", "camera_id", cameraID, "session_id", item.ID, "error", deleteErr)
				continue
			}
			if deleted.Deleted {
				out.DeletedSessions++
			}
		}
	}
	return out, errors.Join(failures...)
}
