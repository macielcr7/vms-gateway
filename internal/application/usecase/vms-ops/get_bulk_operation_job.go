package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
)

func (u Usecase) GetBulkOperationJob(ctx context.Context, rctx requestcontext.RequestContext, jobID uint64, summaryOnly bool) (bulkjobentity.Job, error) {
	if u.BulkOperationJobs == nil {
		return bulkjobentity.Job{}, interfaces.ErrUnavailable
	}
	if summaryOnly {
		return u.BulkOperationJobs.GetBulkOperationJobSummary(ctx, rctx, jobID)
	}
	return u.BulkOperationJobs.GetBulkOperationJob(ctx, rctx, jobID)
}

func (u Usecase) ListBulkOperationJobItems(ctx context.Context, rctx requestcontext.RequestContext, jobID, afterItemID uint64, limit uint32) (bulkjobrepo.ItemPage, error) {
	if u.BulkOperationJobs == nil {
		return bulkjobrepo.ItemPage{}, interfaces.ErrUnavailable
	}
	return u.BulkOperationJobs.ListBulkOperationJobItems(ctx, rctx, jobID, afterItemID, limit)
}
