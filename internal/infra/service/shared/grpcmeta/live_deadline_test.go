package grpcmeta

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestLogLiveDeadline(t *testing.T) {
	var output bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))
	defer slog.SetDefault(old)
	err := status.Error(codes.DeadlineExceeded, "private upstream details")
	LogLiveDeadline(context.Background(), "create_session", time.Now(), err)
	if got := output.String(); !strings.Contains(got, `"cause":"upstream_deadline"`) || !strings.Contains(got, `"stage":"create_session"`) || strings.Contains(got, "private upstream details") {
		t.Fatalf("unexpected log: %s", got)
	}
	output.Reset()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	LogLiveDeadline(ctx, "create_session", time.Now(), err)
	LogLiveDeadline(context.Background(), "create_session", time.Now(), status.Error(codes.Unavailable, "other"))
	if output.Len() != 0 {
		t.Fatalf("unexpected log: %s", output.String())
	}
}
