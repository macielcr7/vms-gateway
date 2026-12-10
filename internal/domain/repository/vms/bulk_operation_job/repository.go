package bulk_operation_job

import (
	"context"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type CreateItemParams struct {
	ResourceKind string
	ResourceID   uint64
}

type CreateParams struct {
	OperationKind  string
	ScopeKind      string
	ScopeID        uint64
	RequestPayload string
	Items          []CreateItemParams
}

type ListFilter struct {
	OperationKind   string
	ScopeKind       string
	ScopeID         uint64
	Status          string
	CreatedByUserID uint64
	Query           string
}

type UpdateParams struct {
	Status         *string
	StatusMessage  *string
	TotalItems     *uint32
	ProcessedItems *uint32
	SucceededItems *uint32
	FailedItems    *uint32
	StartedAt      *time.Time
	CompletedAt    *time.Time
}

type UpdateItemParams struct {
	Status        string
	ResultMessage string
	ProcessedAt   *time.Time
}

type Repository interface {
	CreateBulkOperationJob(ctx context.Context, rctx requestcontext.RequestContext, params CreateParams) (bulkjobentity.Job, error)
	GetBulkOperationJob(ctx context.Context, rctx requestcontext.RequestContext, jobID uint64) (bulkjobentity.Job, error)
	ListBulkOperationJobs(ctx context.Context, rctx requestcontext.RequestContext, filter ListFilter, p pagination.Pagination) ([]bulkjobentity.Job, pagination.Meta, error)
	UpdateBulkOperationJob(ctx context.Context, rctx requestcontext.RequestContext, jobID uint64, params UpdateParams) (bulkjobentity.Job, error)
	UpdateBulkOperationJobItem(ctx context.Context, rctx requestcontext.RequestContext, jobID uint64, resourceKind string, resourceID uint64, params UpdateItemParams) (bulkjobentity.JobItem, error)
}
