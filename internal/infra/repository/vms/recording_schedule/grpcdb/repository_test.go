package grpcdb

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	repo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type schedulesClient struct {
	mediapb.VmsDatabaseMediaServiceClient
	req  *mediapb.ListRecordingSchedulesRequest
	resp *mediapb.ListRecordingSchedulesResponse
}

func (c *schedulesClient) ListRecordingSchedules(_ context.Context, req *mediapb.ListRecordingSchedulesRequest, _ ...grpc.CallOption) (*mediapb.ListRecordingSchedulesResponse, error) {
	c.req = req
	return c.resp, nil
}

func TestListScheduleRunsCompatibility(t *testing.T) {
	client := &schedulesClient{resp: &mediapb.ListRecordingSchedulesResponse{Total: 1, Items: []*mediapb.RecordingSchedule{{Id: 5, CameraId: 12}}}}
	r := New(&grpcdbshared.Client{Media: client})
	ctx := requestcontext.RequestContext{CondominiumID: 17}
	filter, page := repo.ListFilter{CameraID: 12}, pagination.Pagination{Page: 1, PerPage: 10}
	if items, _, err := r.ListRecordingSchedules(t.Context(), ctx, filter, page); err != nil || len(items) != 1 || items[0].Runs != nil {
		t.Fatalf("legacy listing: %+v err=%v", items, err)
	}
	from := time.Now().UTC()
	to := from.Add(time.Hour)
	filter.From, filter.To = &from, &to
	if items, meta, err := r.ListRecordingSchedules(t.Context(), ctx, filter, page); err != interfaces.ErrUnavailable || len(items) > 0 || meta.Total > 0 {
		t.Fatalf("old server returned unfiltered data: %+v meta=%+v err=%v", items, meta, err)
	}
	req := client.req
	if req.Context.CondominiumId != 17 || req.CameraId != 12 || !req.From.AsTime().Equal(from) || !req.To.AsTime().Equal(to) {
		t.Fatalf("missing request filters: %v", req)
	}
	client.resp.TimeWindowApplied = true
	if items, _, err := r.ListRecordingSchedules(t.Context(), ctx, filter, page); err != nil || items[0].Runs == nil || len(items[0].Runs) != 0 {
		t.Fatalf("confirmed empty run list: %+v err=%v", items, err)
	}
	item := client.resp.Items[0]
	id, outcome := uint64(81), "started"
	item.Runs = []*mediapb.RecordingScheduleRun{{ScheduledStart: timestamppb.New(from), RecordingId: &id, Outcome: &outcome}}
	item.RunsTruncated = true
	if items, _, err := r.ListRecordingSchedules(t.Context(), ctx, filter, page); err != nil || !items[0].RunsTruncated || items[0].Runs[0].RecordingID != id {
		t.Fatalf("confirmed page with runs: %+v err=%v", items, err)
	}
	item.Runs[0].ScheduledStart = timestamppb.New(to)
	if _, _, err := r.ListRecordingSchedules(t.Context(), ctx, filter, page); err != interfaces.ErrUnavailable {
		t.Fatalf("unexpected out-of-window result: %v", err)
	}
}
