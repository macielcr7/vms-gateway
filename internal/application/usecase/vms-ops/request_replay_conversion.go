package vmsops

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	replaysessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
)

func (u Usecase) RequestReplayConversion(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID uint64) (replaysessionentity.ReplaySession, error) {
	if u.ReplaySessions == nil || u.ReplayConversions == nil {
		return replaysessionentity.ReplaySession{}, interfaces.ErrUnavailable
	}
	if replaySessionID == 0 {
		return replaysessionentity.ReplaySession{}, interfaces.ErrInvalidArgument
	}

	current, err := u.ReplaySessions.GetReplaySession(ctx, rctx, replaySessionID)
	if err != nil {
		return replaysessionentity.ReplaySession{}, err
	}

	if shouldShortCircuitReplayConversion(current) {
		return current, nil
	}
	if !canQueueReplayConversion(current) {
		return replaysessionentity.ReplaySession{}, interfaces.ErrConflict
	}

	expected := current.ConversionStatus
	updated, err := u.ReplayConversions.UpdateReplaySessionConversion(ctx, rctx, replaySessionID, ConversionUpdatePatch{
		ConversionStatus:             "queued",
		ExpectedConversionStatus:     &expected,
		ExpectedConversionGeneration: &current.ConversionGeneration,
	})
	if err != nil {
		return replaysessionentity.ReplaySession{}, err
	}
	if !updated {
		return replaysessionentity.ReplaySession{}, interfaces.ErrNotFound
	}

	if u.ManualConversionPublisher != nil {
		_ = u.ManualConversionPublisher.PublishReplay(ctx, current.ID, current.FilePath, current.SourceFrameRate)
	}

	queued, err := u.ReplaySessions.GetReplaySession(ctx, rctx, replaySessionID)
	if err != nil {
		current.ConversionStatus = "queued"
		return current, nil
	}
	return queued, nil
}

func shouldShortCircuitReplayConversion(item replaysessionentity.ReplaySession) bool {
	switch item.ConversionStatus {
	case "queued", "converting":
		return true
	default:
		return isReplayAlreadyPlayable(item)
	}
}

func canQueueReplayConversion(item replaysessionentity.ReplaySession) bool {
	if item.Status != "completed" {
		return false
	}
	if strings.TrimSpace(item.FilePath) == "" {
		return false
	}
	switch item.ConversionStatus {
	case "pending", "failed", "skipped":
		return !isReplayAlreadyPlayable(item)
	default:
		return false
	}
}

func isReplayAlreadyPlayable(item replaysessionentity.ReplaySession) bool {
	if strings.TrimSpace(item.Mp4FilePath) != "" {
		return true
	}
	return strings.EqualFold(filepath.Ext(strings.TrimSpace(item.FilePath)), ".mp4")
}
