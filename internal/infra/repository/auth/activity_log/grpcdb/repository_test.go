package grpcdb

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	activitylog "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
)

type activityCounter struct {
	authpb.VmsDatabaseAuthServiceClient
	last *authpb.CountUserActivityLogsRequest
}

func (c *activityCounter) CountUserActivityLogs(_ context.Context, req *authpb.CountUserActivityLogsRequest, _ ...grpc.CallOption) (*authpb.CountUserActivityLogsResponse, error) {
	c.last = req
	return &authpb.CountUserActivityLogsResponse{Total: 5}, nil
}

func TestActivityCountForwardsOptionalStartTime(t *testing.T) {
	counter := &activityCounter{}
	repo := New(&grpcdbshared.Client{Auth: counter})
	for _, start := range []time.Time{{}, time.Now().Add(-24 * time.Hour)} {
		count, err := repo.CountActivityLogs(context.Background(), requestcontext.RequestContext{}, activitylog.ListFilter{Action: "auth.sso.denied", CreatedSince: start})
		if err != nil || count != 5 || counter.last.GetAction() != "auth.sso.denied" {
			t.Fatalf("count=%d err=%v", count, err)
		}
		ts := counter.last.GetCreatedSince()
		if (ts == nil) != start.IsZero() || (ts != nil && !ts.AsTime().Equal(start)) {
			t.Fatalf("unexpected lower bound %v", ts)
		}
	}
}
