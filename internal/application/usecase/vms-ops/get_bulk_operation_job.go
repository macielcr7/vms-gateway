package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
)

func (u Usecase) GetBulkOperationJob(ctx context.Context, rctx requestcontext.RequestContext, jobID uint64) (bulkjobentity.Job, error) {
	if u.BulkOperationJobs == nil {
		return bulkjobentity.Job{}, interfaces.ErrUnavailable
	}
	return u.BulkOperationJobs.GetBulkOperationJob(ctx, rctx, jobID)
}
