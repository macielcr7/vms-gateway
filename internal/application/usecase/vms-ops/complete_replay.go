package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	replaysessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
)

type CompleteReplayInput struct {
	ReplaySessionID uint64
	Status          string
	SourceFrameRate string
}

func (u Usecase) CompleteReplay(ctx context.Context, rctx requestcontext.RequestContext, input CompleteReplayInput) error {
	if u.ReplaySessions == nil {
		return interfaces.ErrUnavailable
	}
	if input.ReplaySessionID == 0 {
		return interfaces.ErrInvalidArgument
	}

	status := normalizeTerminalStatus(input.Status)
	if !isTerminalStatus(status) {
		return interfaces.ErrInvalidArgument
	}

	var existing replaysessionentity.ReplaySession
	existingLoaded := false
	sourceFrameRate := input.SourceFrameRate
	if status == terminalStatusFailed {
		sourceFrameRate = ""
		if current, err := u.ReplaySessions.GetReplaySession(ctx, rctx, input.ReplaySessionID); err == nil {
			existing = current
			existingLoaded = true
		}
	}

	if err := u.ReplaySessions.UpdateReplaySessionStatus(ctx, rctx, input.ReplaySessionID, status, "", sourceFrameRate); err != nil {
		return err
	}
	if status == terminalStatusFailed {
		var replayForAlert *replaysessionentity.ReplaySession
		if existingLoaded {
			replayForAlert = &existing
		}
		u.emitReplayInterruptedAlert(ctx, rctx, input.ReplaySessionID, replayForAlert)
	}
	return nil
}
