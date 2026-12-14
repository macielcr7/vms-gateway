package grpcmeta

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// LogLiveDeadline records an upstream RPC deadline without changing its error.
func LogLiveDeadline(ctx context.Context, stage string, started time.Time, err error) {
	if status.Code(err) != codes.DeadlineExceeded || ctx.Err() != nil {
		return
	}
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
		return
	}
	slog.Warn("live upstream RPC deadline", "stage", stage, "cause", "upstream_deadline", "elapsed_ms", time.Since(started).Milliseconds())
}
