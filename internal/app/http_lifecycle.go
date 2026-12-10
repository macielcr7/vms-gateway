package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

func drainHTTP(server *http.Server, transfers *middleware.MediaTransfers, budget, delay time.Duration) error {
	if budget <= 0 {
		budget = 25 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()

	transfers.BeginDrain()
	// Allow the readiness change to reach the load balancer before closing sockets.
	if delay > 0 {
		timer := time.NewTimer(min(delay, budget/2))
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
		}
	}
	transfers.CloseActive()
	if err := server.Shutdown(ctx); err != nil {
		return errors.Join(err, server.Close(), transfers.Wait(ctx))
	}
	return transfers.Wait(ctx)
}
