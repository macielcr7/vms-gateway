package grpcdb

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	schedule "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
	shared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	pb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type coverageMediaClient struct {
	pb.VmsDatabaseMediaServiceClient
	req   *pb.ListRecordingCoverageRequest
	resp  *pb.ListRecordingCoverageResponse
	err   error
	calls int
}

func (c *coverageMediaClient) ListRecordingCoverage(_ context.Context, req *pb.ListRecordingCoverageRequest, _ ...grpc.CallOption) (*pb.ListRecordingCoverageResponse, error) {
	c.calls++
	c.req = req
	return c.resp, c.err
}

func TestCoverageRepositoryForwardsPaginationAndFilters(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	row := &pb.RecordingCoverageObservation{CondominiumId: 11, DvrId: 22, CameraId: 33, ScheduledStart: timestamppb.New(from), ScheduledEnd: timestamppb.New(from.Add(time.Hour))}
	client := &coverageMediaClient{resp: &pb.ListRecordingCoverageResponse{Items: []*pb.RecordingCoverageObservation{row}, NextPageToken: "Yg"}}
	repo := New(&shared.Client{Media: client})
	f := schedule.CoverageFilter{From: from, To: from.Add(24 * time.Hour), CondominiumID: 11, DvrID: 22, CameraID: 33, PageSize: 1, PageToken: "YQ"}
	rctx := requestcontext.RequestContext{UserID: 7, CondominiumID: 11}
	got, err := repo.ListCoverage(t.Context(), rctx, f)
	if err != nil || client.calls != 1 || len(got.Items) != 1 || got.Truncated || got.NextPageToken != "Yg" {
		t.Fatalf("report=%+v calls=%d err=%v", got, client.calls, err)
	}
	req := client.req
	if req.GetContext().GetUserId() != 7 || req.GetContext().GetCondominiumId() != 11 || !req.GetFrom().AsTime().Equal(f.From) || !req.GetTo().AsTime().Equal(f.To) ||
		req.GetCondominiumId() != 11 || req.GetDvrId() != 22 || req.GetCameraId() != 33 || req.GetPageSize() != 1 || req.GetPageToken() != "YQ" {
		t.Fatalf("incorrect gRPC request: %+v", req)
	}
}

func TestCoverageRepositoryDoesNotExposePartialOrOversizedResults(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	row := &pb.RecordingCoverageObservation{CameraId: 33, ScheduledStart: timestamppb.New(from), ScheduledEnd: timestamppb.New(from.Add(time.Hour))}
	for _, tc := range []struct {
		name      string
		size      uint32
		response  *pb.ListRecordingCoverageResponse
		wantErr   error
		truncated bool
	}{
		{name: "legacy truncated", response: &pb.ListRecordingCoverageResponse{Truncated: true, Items: []*pb.RecordingCoverageObservation{row}, NextPageToken: "YQ"}, truncated: true},
		{name: "paged truncated", size: 1, response: &pb.ListRecordingCoverageResponse{Truncated: true, Items: []*pb.RecordingCoverageObservation{row}, NextPageToken: "YQ"}, truncated: true},
		{name: "old server ignores page size", size: 1, response: &pb.ListRecordingCoverageResponse{Items: []*pb.RecordingCoverageObservation{row, row}}, wantErr: interfaces.ErrUnavailable},
		{name: "token on legacy response", response: &pb.ListRecordingCoverageResponse{NextPageToken: "YQ"}, wantErr: interfaces.ErrUnavailable},
		{name: "invalid server token", size: 1, response: &pb.ListRecordingCoverageResponse{NextPageToken: "bad="}, wantErr: interfaces.ErrUnavailable},
		{name: "wrong scoped item", size: 1, response: &pb.ListRecordingCoverageResponse{Items: []*pb.RecordingCoverageObservation{row}}, wantErr: interfaces.ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &coverageMediaClient{resp: tc.response}
			f := schedule.CoverageFilter{From: from, To: from.Add(time.Hour), PageSize: tc.size}
			if tc.name == "wrong scoped item" {
				f.CameraID = 34
			}
			got, err := New(&shared.Client{Media: client}).ListCoverage(t.Context(), requestcontext.RequestContext{}, f)
			if err != tc.wantErr || got.Truncated != tc.truncated || len(got.Items) != 0 || got.NextPageToken != "" || client.calls != 1 {
				t.Fatalf("report=%+v calls=%d err=%v", got, client.calls, err)
			}
		})
	}
	client := &coverageMediaClient{err: status.Error(codes.InvalidArgument, "invalid token")}
	if _, err := New(&shared.Client{Media: client}).ListCoverage(t.Context(), requestcontext.RequestContext{}, schedule.CoverageFilter{From: from, To: from.Add(time.Hour), PageSize: 1, PageToken: "YQ"}); err != interfaces.ErrInvalidArgument || client.calls != 1 {
		t.Fatalf("invalid token mapping err=%v calls=%d", err, client.calls)
	}
}
