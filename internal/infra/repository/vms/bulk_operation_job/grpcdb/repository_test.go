package grpcdb

import (
	"context"
	"reflect"
	"strings"
	"testing"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc"
)

func TestGetBulkOperationJobPreservesInlineResultsAndOffersPagesForLargeJobs(t *testing.T) {
	for _, tt := range []struct {
		name      string
		count     int
		result    string
		paginated bool
	}{
		{name: "small job", count: 75, result: "result"},
		{name: "large job", count: 75, result: strings.Repeat("x", 65_535), paginated: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &jobMediaStub{t: t, count: tt.count, result: tt.result}
			repo := New(&grpcdbshared.Client{Media: client})
			summary, err := repo.GetBulkOperationJobSummary(t.Context(), requestcontext.RequestContext{}, 7)
			if err != nil || summary.TotalItems != uint32(tt.count) || len(summary.Items) != 0 || len(client.cursors) != 0 {
				t.Fatalf("summary = %+v, cursors=%v, err=%v", summary, client.cursors, err)
			}
			job, err := repo.GetBulkOperationJob(t.Context(), requestcontext.RequestContext{}, 7)
			if err != nil || job.ItemsPaginated != tt.paginated || !reflect.DeepEqual(client.cursors, []uint64{0, 50}) {
				t.Fatalf("detail: paginated=%t cursors=%v err=%v", job.ItemsPaginated, client.cursors, err)
			}
			if tt.paginated {
				if len(job.Items) != 0 {
					t.Fatalf("detail returned a partial inline list with %d items", len(job.Items))
				}
				page, err := repo.ListBulkOperationJobItems(t.Context(), requestcontext.RequestContext{}, 7, 50, 25)
				if err != nil || len(page.Items) != 25 || page.Items[0].ResultMessage != tt.result || page.NextAfterItemID != 0 {
					t.Fatalf("paged detail: items=%d cursor=%d err=%v", len(page.Items), page.NextAfterItemID, err)
				}
				return
			}
			if len(job.Items) != tt.count || job.Items[50].ResultMessage != tt.result || job.Items[50].ID != 51 {
				t.Fatalf("detail did not preserve all results: items=%d", len(job.Items))
			}
		})
	}
}

func TestUpdateBulkOperationJobReadsOnlyTheSummaryByDefault(t *testing.T) {
	client := &jobMediaStub{t: t, count: 1, result: "recorded"}
	repo := New(&grpcdbshared.Client{Media: client})
	job, err := repo.UpdateBulkOperationJob(t.Context(), requestcontext.RequestContext{}, 7, bulkjobrepo.UpdateParams{})
	if err != nil || len(job.Items) != 0 || len(client.cursors) != 0 {
		t.Fatalf("default update: items=%d cursors=%v err=%v", len(job.Items), client.cursors, err)
	}
	job, err = repo.UpdateBulkOperationJob(t.Context(), requestcontext.RequestContext{}, 7, bulkjobrepo.UpdateParams{IncludeItems: true})
	if err != nil || len(job.Items) != 1 || job.Items[0].ResultMessage != "recorded" {
		t.Fatalf("compatible update: items=%d err=%v", len(job.Items), err)
	}
}

type jobMediaStub struct {
	mediapb.VmsDatabaseMediaServiceClient
	t       *testing.T
	cursors []uint64
	count   int
	result  string
}

func (s *jobMediaStub) GetBulkOperationJob(_ context.Context, req *mediapb.GetBulkOperationJobRequest, _ ...grpc.CallOption) (*mediapb.GetBulkOperationJobResponse, error) {
	if req.GetJobId() != 7 || !req.GetSummaryOnly() {
		s.t.Fatalf("unexpected get request: %v", req)
	}
	return &mediapb.GetBulkOperationJobResponse{Job: &mediapb.BulkOperationJob{Id: 7, TotalItems: uint32(s.count)}}, nil
}

func (s *jobMediaStub) UpdateBulkOperationJob(_ context.Context, req *mediapb.UpdateBulkOperationJobRequest, _ ...grpc.CallOption) (*mediapb.UpdateBulkOperationJobResponse, error) {
	if req.GetJobId() != 7 || !req.GetSummaryOnly() {
		s.t.Fatalf("unexpected update request: %v", req)
	}
	return &mediapb.UpdateBulkOperationJobResponse{Job: &mediapb.BulkOperationJob{Id: 7, TotalItems: uint32(s.count)}}, nil
}

func (s *jobMediaStub) ListBulkOperationJobItems(_ context.Context, req *mediapb.ListBulkOperationJobItemsRequest, _ ...grpc.CallOption) (*mediapb.ListBulkOperationJobItemsResponse, error) {
	s.cursors = append(s.cursors, req.GetAfterItemId())
	end := min(int(req.GetAfterItemId())+int(req.GetLimit()), s.count)
	page := &mediapb.ListBulkOperationJobItemsResponse{}
	for id := int(req.GetAfterItemId()) + 1; id <= end; id++ {
		page.Items = append(page.Items, &mediapb.BulkOperationJobItem{Id: uint64(id), JobId: req.GetJobId(), ResultMessage: s.result})
	}
	if end < s.count {
		page.NextAfterItemId = uint64(end)
	}
	return page, nil
}
