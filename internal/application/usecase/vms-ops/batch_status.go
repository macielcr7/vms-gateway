package vmsops

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

func (u Usecase) statusWriteContext(ctx context.Context) (context.Context, context.CancelFunc) {
	timeout := u.StatusWriteTimeout
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	return context.WithTimeout(context.WithoutCancel(ctx), timeout)
}

func (u Usecase) writeRecordingStatus(ctx context.Context, rctx requestcontext.RequestContext, id uint64, status, message string) error {
	writeCtx, cancel := u.statusWriteContext(ctx)
	defer cancel()
	err := retryStatusWrite(writeCtx, func() error {
		return u.Recordings.UpdateRecordingStatus(writeCtx, rctx, id, status, message, "", nil)
	})
	if err != nil {
		slog.Error("recording status update failed", "recording_id", id, "target_status", status, "error", err)
	}
	return err
}

func (u Usecase) writeReplayStatus(ctx context.Context, rctx requestcontext.RequestContext, id uint64, status, message string) error {
	writeCtx, cancel := u.statusWriteContext(ctx)
	defer cancel()
	err := retryStatusWrite(writeCtx, func() error {
		return u.ReplaySessions.UpdateReplaySessionStatus(writeCtx, rctx, id, status, message, "")
	})
	if err != nil {
		slog.Error("replay status update failed", "replay_session_id", id, "target_status", status, "error", err)
	}
	return err
}

// The Database conditions these provisional writes on non-completed capture.
// This permits one retry after an ambiguous transient failure within the same budget.
func retryStatusWrite(ctx context.Context, write func() error) error {
	err := write()
	if errors.Is(err, interfaces.ErrUnavailable) && ctx.Err() == nil {
		return write()
	}
	return err
}
