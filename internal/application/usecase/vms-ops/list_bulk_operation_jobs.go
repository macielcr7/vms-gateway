package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
)

func (u Usecase) ListBulkOperationJobs(ctx context.Context, rctx requestcontext.RequestContext, filter bulkjobrepo.ListFilter, p pagination.Pagination) ([]bulkjobentity.Job, pagination.Meta, error) {
	if u.BulkOperationJobs == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	return u.BulkOperationJobs.ListBulkOperationJobs(ctx, rctx, filter, p)
}
