package grpcdb

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	repo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc"
)

type listingClient struct {
	mediapb.VmsDatabaseMediaServiceClient
	request  *mediapb.ListReplaySessionsRequest
	response *mediapb.ListReplaySessionsResponse
}

func TestReplayOnlyMapsPositiveMP4Measurements(t *testing.T) {
	for _, seconds := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1)), 12.375} {
		item, err := mapReplaySessionEntity(&mediapb.ReplaySession{Mp4DurationSeconds: seconds})
		if err != nil || (item.Mp4DurationSeconds != nil) != (seconds == 12.375) ||
			(item.Mp4DurationSeconds != nil && *item.Mp4DurationSeconds != seconds) {
			t.Fatalf("seconds=%v item=%+v err=%v", seconds, item, err)
		}
	}
}

func (c *listingClient) ListReplaySessions(_ context.Context, req *mediapb.ListReplaySessionsRequest, _ ...grpc.CallOption) (*mediapb.ListReplaySessionsResponse, error) {
	c.request = req
	return c.response, nil
}

func TestListReplaySessionsRequiresServerConfirmationOnlyForWindow(t *testing.T) {
	client := &listingClient{response: &mediapb.ListReplaySessionsResponse{
		Page: 2, PerPage: 3, Total: 4, Items: []*mediapb.ReplaySession{{Id: 91, CameraId: 7}},
	}}
	r := New(&grpcdbshared.Client{Media: client})
	ctx := requestcontext.RequestContext{UserID: 19, CondominiumID: 3}
	p := pagination.Pagination{Page: 2, PerPage: 3, Order: "desc", Sort: "start_time"}
	f := repo.ListFilter{CameraID: 7}
	if items, meta, err := r.ListReplaySessions(t.Context(), ctx, p, f); err != nil || len(items) != 1 || meta.Total != 4 || client.request.From != nil || client.request.To != nil {
		t.Fatalf("legacy request: items=%v meta=%v err=%v", items, meta, err)
	}
	from := time.Date(2026, 6, 12, 9, 0, 0, 0, time.FixedZone("UTC-3", -3*3600))
	to := from.Add(time.Hour)
	f.From, f.To = &from, &to
	if items, meta, err := r.ListReplaySessions(t.Context(), ctx, p, f); err != interfaces.ErrUnavailable || len(items) != 0 || meta.Total != 0 {
		t.Fatalf("old server leaked an unfiltered result: items=%v meta=%v err=%v", items, meta, err)
	}
	req := client.request
	if req.CameraId != 7 || req.Context.CondominiumId != 3 || req.Context.UserId != 19 ||
		!req.From.AsTime().Equal(from) || !req.To.AsTime().Equal(to) || req.Page != 2 || req.PerPage != 3 {
		t.Fatalf("unexpected request: %v", req)
	}
	client.response.TimeWindowApplied = true
	client.response.Items, client.response.Total = nil, 0
	if items, meta, err := r.ListReplaySessions(t.Context(), ctx, p, f); err != nil || len(items) != 0 || meta.Total != 0 || meta.Page != 2 {
		t.Fatalf("confirmed empty page: items=%v meta=%v err=%v", items, meta, err)
	}
}
