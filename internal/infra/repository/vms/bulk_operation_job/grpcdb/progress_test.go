package grpcdb

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func TestCompleteBulkOperationJobBoundsRequests(t *testing.T) {
	for _, test := range []struct {
		name, message string
		count         int
		batchSizes    []int
	}{
		{name: "item limit", message: "agenda criada", count: 205, batchSizes: []int{100, 100, 5}},
		{name: "byte limit", message: strings.Repeat("é", 32767), count: 17, batchSizes: []int{7, 7, 3}},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &jobProgressMediaStub{}
			repo := New(&grpcdbshared.Client{Media: client})
			params := progressParams(test.count, test.message)
			job, err := repo.CompleteBulkOperationJob(t.Context(), requestcontext.RequestContext{}, 7, params)
			if err != nil || job.ID != 7 || client.legacyCompletion != nil || len(client.legacyItems) != 0 {
				t.Fatalf("complete: job=%+v err=%v", job, err)
			}
			var sizes []int
			resourceID := uint64(1)
			for i, req := range client.batches {
				sizes = append(sizes, len(req.GetItems()))
				if size := proto.Size(req); size > maxProgressBytes || len(req.GetItems()) > maxProgressItems {
					t.Fatalf("batch %d exceeds limit: bytes=%d items=%d", i, size, len(req.GetItems()))
				}
				if last := i == len(test.batchSizes)-1; (req.GetCompletion() != nil) != last {
					t.Fatalf("unexpected completion on batch %d", i)
				}
				for _, item := range req.GetItems() {
					if item.GetResourceId() != resourceID || item.GetResultMessage() != test.message {
						t.Fatalf("result changed for resource %d", resourceID)
					}
					resourceID++
				}
			}
			if !reflect.DeepEqual(sizes, test.batchSizes) {
				t.Fatalf("batch sizes %v, want %v", sizes, test.batchSizes)
			}
		})
	}
}

func TestCompleteBulkOperationJobFallsBackOnlyWhenFirstBatchIsUnimplemented(t *testing.T) {
	for _, test := range []struct {
		name        string
		codes       []codes.Code
		wantError   error
		wantBatches int
		wantLegacy  bool
	}{
		{name: "legacy rollout", codes: []codes.Code{codes.Unimplemented}, wantBatches: 1, wantLegacy: true},
		{name: "conflict", codes: []codes.Code{codes.FailedPrecondition}, wantBatches: 1, wantError: interfaces.ErrConflict},
		{name: "old replica after progress", codes: []codes.Code{codes.OK, codes.Unimplemented}, wantBatches: 2, wantError: interfaces.ErrNotImplemented},
		{name: "uncertain first batch then old replica", codes: []codes.Code{codes.Unavailable, codes.Unimplemented}, wantBatches: 2, wantError: interfaces.ErrNotImplemented},
		{name: "retry lost response", codes: []codes.Code{codes.Unavailable, codes.OK}, wantBatches: 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &jobProgressMediaStub{codes: test.codes}
			repo := New(&grpcdbshared.Client{Media: client})
			params := progressParams(101, "resultado")
			params.Items[0].Status = "failed"
			_, err := repo.CompleteBulkOperationJob(t.Context(), requestcontext.RequestContext{}, 7, params)
			if !errors.Is(err, test.wantError) || len(client.batches) != test.wantBatches {
				t.Fatalf("complete err=%v, batches=%d", err, len(client.batches))
			}
			if !test.wantLegacy {
				if client.legacyCompletion != nil || len(client.legacyItems) != 0 {
					t.Fatal("progress fell back to single item writes")
				}
				if test.codes[0] == codes.Unavailable && !proto.Equal(client.batches[0], client.batches[1]) {
					t.Fatal("retry changed the request after an uncertain commit")
				}
				return
			}
			if len(client.legacyItems) != len(params.Items) || client.legacyItems[0].GetStatus() != "failed" || client.legacyCompletion.GetStatus() != "partial" || client.legacyCompletion.GetSucceededItems() != 100 || client.legacyCompletion.GetFailedItems() != 1 {
				t.Fatalf("legacy completion: items=%d aggregate=%v", len(client.legacyItems), client.legacyCompletion)
			}
		})
	}
}

type jobProgressMediaStub struct {
	mediapb.VmsDatabaseMediaServiceClient
	codes            []codes.Code
	batches          []*mediapb.RecordBulkOperationJobProgressRequest
	legacyItems      []*mediapb.UpdateBulkOperationJobItemRequest
	legacyCompletion *mediapb.UpdateBulkOperationJobRequest
}

func (s *jobProgressMediaStub) RecordBulkOperationJobProgress(_ context.Context, req *mediapb.RecordBulkOperationJobProgressRequest, _ ...grpc.CallOption) (*mediapb.RecordBulkOperationJobProgressResponse, error) {
	n := len(s.batches)
	s.batches = append(s.batches, req)
	if n < len(s.codes) && s.codes[n] != codes.OK {
		return nil, status.Error(s.codes[n], "fixture")
	}
	return &mediapb.RecordBulkOperationJobProgressResponse{Job: &mediapb.BulkOperationJob{Id: req.GetJobId()}}, nil
}

func (s *jobProgressMediaStub) UpdateBulkOperationJobItem(_ context.Context, req *mediapb.UpdateBulkOperationJobItemRequest, _ ...grpc.CallOption) (*mediapb.UpdateBulkOperationJobItemResponse, error) {
	s.legacyItems = append(s.legacyItems, req)
	return &mediapb.UpdateBulkOperationJobItemResponse{Item: &mediapb.BulkOperationJobItem{Id: req.GetResourceId()}}, nil
}

func (s *jobProgressMediaStub) UpdateBulkOperationJob(_ context.Context, req *mediapb.UpdateBulkOperationJobRequest, _ ...grpc.CallOption) (*mediapb.UpdateBulkOperationJobResponse, error) {
	s.legacyCompletion = req
	return &mediapb.UpdateBulkOperationJobResponse{Job: &mediapb.BulkOperationJob{Id: req.GetJobId()}}, nil
}

func progressParams(count int, message string) bulkjobrepo.CompleteParams {
	now := time.Now().UTC()
	params := bulkjobrepo.CompleteParams{ProcessedAt: now, CompletedAt: now, StatusMessage: "resultado final"}
	params.Items = make([]bulkjobrepo.ItemResult, count)
	for i := range params.Items {
		params.Items[i] = bulkjobrepo.ItemResult{ResourceKind: "camera", ResourceID: uint64(i + 1), Status: "completed", ResultMessage: message}
	}
	return params
}
