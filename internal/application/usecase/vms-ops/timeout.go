package vmsops

import (
	"context"
	"time"
)

const liveStreamCompensationTimeout = 5 * time.Second

type timeoutCtx struct {
	context.Context
	cancel context.CancelFunc
}

func withTimeout(ctx context.Context, d time.Duration) context.Context {
	if d <= 0 {
		return ctx
	}
	c, cancel := context.WithTimeout(ctx, d)
	return timeoutCtx{Context: c, cancel: cancel}
}

func cancelTimeout(ctx context.Context) {
	if tc, ok := ctx.(timeoutCtx); ok && tc.cancel != nil {
		tc.cancel()
	}
}

func (u Usecase) liveStreamCompensationContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), liveStreamCompensationTimeout)
}
