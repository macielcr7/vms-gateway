package grpcdb

import (
	"context"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
)

const (
	maxProgressItems      = 100
	maxProgressBytes      = 512 * 1024
	maxResultMessageBytes = 65_535
)

// CompleteBulkOperationJob records results in bounded batches and completes the job in the last batch.
func (r *Repository) CompleteBulkOperationJob(ctx context.Context, rctx requestcontext.RequestContext, jobID uint64, params bulkjobrepo.CompleteParams) (bulkjobentity.Job, error) {
	base := &mediapb.RecordBulkOperationJobProgressRequest{
		Context:     grpcdbshared.ToCommonRequestContext(rctx),
		JobId:       jobID,
		ProcessedAt: timestamppb.New(params.ProcessedAt),
		Completion: &mediapb.BulkOperationJobCompletion{
			StatusMessage: params.StatusMessage,
			CompletedAt:   timestamppb.New(params.CompletedAt),
		},
	}
	baseBytes := proto.Size(base)
	if baseBytes > maxProgressBytes {
		return bulkjobentity.Job{}, fmt.Errorf("%w: job completion exceeds the byte limit", interfaces.ErrInvalidArgument)
	}
	items := make([]*mediapb.BulkOperationJobItemResult, 0, len(params.Items))
	itemSizes := make([]int, 0, len(params.Items))
	for _, result := range params.Items {
		if len(result.ResultMessage) > maxResultMessageBytes {
			return bulkjobentity.Job{}, fmt.Errorf("%w: job item result exceeds the byte limit", interfaces.ErrInvalidArgument)
		}
		item := &mediapb.BulkOperationJobItemResult{
			ResourceKind:  result.ResourceKind,
			ResourceId:    result.ResourceID,
			Status:        result.Status,
			ResultMessage: result.ResultMessage,
		}
		// Size the repeated field with its protobuf tag and length prefix.
		size := proto.Size(&mediapb.RecordBulkOperationJobProgressRequest{Items: []*mediapb.BulkOperationJobItemResult{item}})
		if baseBytes+size > maxProgressBytes {
			return bulkjobentity.Job{}, fmt.Errorf("%w: job item exceeds the batch byte limit", interfaces.ErrInvalidArgument)
		}
		items = append(items, item)
		itemSizes = append(itemSizes, size)
	}

	for start := 0; ; {
		end, batchBytes := start, baseBytes
		for end < len(items) && end-start < maxProgressItems && batchBytes+itemSizes[end] <= maxProgressBytes {
			batchBytes += itemSizes[end]
			end++
		}
		last := end == len(items)
		req := &mediapb.RecordBulkOperationJobProgressRequest{
			Context:     base.Context,
			JobId:       base.JobId,
			Items:       items[start:end],
			ProcessedAt: base.ProcessedAt,
		}
		if last {
			req.Completion = base.Completion
		}
		resp, err := r.client.Media.RecordBulkOperationJobProgress(ctx, req)
		if start == 0 && status.Code(err) == codes.Unimplemented {
			return r.completeWithSingleItemUpdates(ctx, rctx, jobID, params)
		}
		if (status.Code(err) == codes.Unavailable || status.Code(err) == codes.DeadlineExceeded) && ctx.Err() == nil {
			// The transaction may have committed before the reply was lost. Retry the same results.
			resp, err = r.client.Media.RecordBulkOperationJobProgress(ctx, req)
		}
		if err != nil {
			return bulkjobentity.Job{}, grpcdbshared.MapGRPCError(err)
		}
		if resp.GetJob().GetId() != jobID {
			return bulkjobentity.Job{}, fmt.Errorf("invalid bulk operation job progress response")
		}
		if last {
			return r.jobResponse(ctx, rctx, resp.GetJob(), params.IncludeItems)
		}
		start = end
	}
}

func (r *Repository) completeWithSingleItemUpdates(ctx context.Context, rctx requestcontext.RequestContext, jobID uint64, params bulkjobrepo.CompleteParams) (bulkjobentity.Job, error) {
	var succeeded, failed uint32
	for _, item := range params.Items {
		if _, err := r.UpdateBulkOperationJobItem(ctx, rctx, jobID, item.ResourceKind, item.ResourceID, bulkjobrepo.UpdateItemParams{
			Status:        item.Status,
			ResultMessage: item.ResultMessage,
			ProcessedAt:   &params.ProcessedAt,
		}); err != nil {
			return bulkjobentity.Job{}, err
		}
		if item.Status == "completed" {
			succeeded++
		} else {
			failed++
		}
	}
	processed, finalStatus := succeeded+failed, "completed"
	if failed > 0 && succeeded == 0 {
		finalStatus = "failed"
	} else if failed > 0 {
		finalStatus = "partial"
	}
	return r.UpdateBulkOperationJob(ctx, rctx, jobID, bulkjobrepo.UpdateParams{
		Status:         &finalStatus,
		StatusMessage:  &params.StatusMessage,
		ProcessedItems: &processed,
		SucceededItems: &succeeded,
		FailedItems:    &failed,
		CompletedAt:    &params.CompletedAt,
		IncludeItems:   params.IncludeItems,
	})
}
