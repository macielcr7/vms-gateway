package vmsops

import (
	"context"
	"errors"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	replaysessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
)

type CompleteReplayInput struct {
	ReplaySessionID   uint64
	CaptureGeneration uint64
	Status            string
	SourceFrameRate   string
}

func (u Usecase) CompleteReplay(ctx context.Context, rctx requestcontext.RequestContext, input CompleteReplayInput) (bool, error) {
	captures, ok := u.ReplaySessions.(replaysessionrepo.CaptureRepository)
	if !ok {
		return false, interfaces.ErrUnavailable
	}
	if input.ReplaySessionID == 0 {
		return false, interfaces.ErrInvalidArgument
	}

	status := normalizeTerminalStatus(input.Status)
	if !isTerminalStatus(status) {
		return false, interfaces.ErrInvalidArgument
	}

	result, err := captures.UpdateReplayCapture(ctx, rctx, input.ReplaySessionID, input.CaptureGeneration, status, "", input.SourceFrameRate)
	if errors.Is(err, interfaces.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if result.Changed && status == terminalStatusFailed {
		current, err := u.ReplaySessions.GetReplaySession(ctx, rctx, input.ReplaySessionID)
		if err == nil && current.CaptureGeneration == input.CaptureGeneration {
			u.emitReplayInterruptedAlert(ctx, rctx, input.ReplaySessionID, &current)
		} else {
			u.emitReplayInterruptedAlert(ctx, rctx, input.ReplaySessionID, nil)
		}
	}
	return result.Accepted, nil
}
