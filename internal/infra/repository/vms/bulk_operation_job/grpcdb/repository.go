package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) CreateBulkOperationJob(ctx context.Context, rctx requestcontext.RequestContext, params bulkjobrepo.CreateParams) (bulkjobentity.Job, error) {
	items := make([]*mediapb.CreateBulkOperationJobItem, 0, len(params.Items))
	for _, item := range params.Items {
		items = append(items, &mediapb.CreateBulkOperationJobItem{
			ResourceKind: item.ResourceKind,
			ResourceId:   item.ResourceID,
		})
	}
	resp, err := r.client.Media.CreateBulkOperationJob(ctx, &mediapb.CreateBulkOperationJobRequest{
		Context:            grpcdbshared.ToCommonRequestContext(rctx),
		OperationKind:      params.OperationKind,
		ScopeKind:          params.ScopeKind,
		ScopeId:            params.ScopeID,
		RequestPayloadJson: params.RequestPayload,
		Items:              items,
		CreatedByUserId:    rctx.UserID,
	})
	if err != nil {
		return bulkjobentity.Job{}, grpcdbshared.MapGRPCError(err)
	}
	return mapBulkOperationJob(resp.GetJob())
}

func (r *Repository) GetBulkOperationJob(ctx context.Context, rctx requestcontext.RequestContext, jobID uint64) (bulkjobentity.Job, error) {
	resp, err := r.client.Media.GetBulkOperationJob(ctx, &mediapb.GetBulkOperationJobRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		JobId:   jobID,
	})
	if err != nil {
		return bulkjobentity.Job{}, grpcdbshared.MapGRPCError(err)
	}
	return mapBulkOperationJob(resp.GetJob())
}

func (r *Repository) ListBulkOperationJobs(ctx context.Context, rctx requestcontext.RequestContext, filter bulkjobrepo.ListFilter, p pagination.Pagination) ([]bulkjobentity.Job, pagination.Meta, error) {
	resp, err := r.client.Media.ListBulkOperationJobs(ctx, &mediapb.ListBulkOperationJobsRequest{
		Context:         grpcdbshared.ToCommonRequestContext(rctx),
		Page:            p.Page,
		PerPage:         p.PerPage,
		Sort:            p.Sort,
		Order:           p.Order,
		Query:           p.Query,
		OperationKind:   filter.OperationKind,
		ScopeKind:       filter.ScopeKind,
		ScopeId:         filter.ScopeID,
		Status:          filter.Status,
		CreatedByUserId: filter.CreatedByUserID,
	})
	if err != nil {
		return nil, pagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}
	items := make([]bulkjobentity.Job, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		mapped, mapErr := mapBulkOperationJob(item)
		if mapErr != nil {
			return nil, pagination.Meta{}, mapErr
		}
		items = append(items, mapped)
	}
	return items, pagination.Meta{
		Page:    resp.GetPage(),
		PerPage: resp.GetPerPage(),
		Total:   resp.GetTotal(),
	}, nil
}

func (r *Repository) UpdateBulkOperationJob(ctx context.Context, rctx requestcontext.RequestContext, jobID uint64, params bulkjobrepo.UpdateParams) (bulkjobentity.Job, error) {
	resp, err := r.client.Media.UpdateBulkOperationJob(ctx, &mediapb.UpdateBulkOperationJobRequest{
		Context:        grpcdbshared.ToCommonRequestContext(rctx),
		JobId:          jobID,
		Status:         params.Status,
		StatusMessage:  params.StatusMessage,
		TotalItems:     params.TotalItems,
		ProcessedItems: params.ProcessedItems,
		SucceededItems: params.SucceededItems,
		FailedItems:    params.FailedItems,
		StartedAt:      grpcdbshared.TimeToTsOptional(params.StartedAt),
		CompletedAt:    grpcdbshared.TimeToTsOptional(params.CompletedAt),
	})
	if err != nil {
		return bulkjobentity.Job{}, grpcdbshared.MapGRPCError(err)
	}
	return mapBulkOperationJob(resp.GetJob())
}

func (r *Repository) UpdateBulkOperationJobItem(ctx context.Context, rctx requestcontext.RequestContext, jobID uint64, resourceKind string, resourceID uint64, params bulkjobrepo.UpdateItemParams) (bulkjobentity.JobItem, error) {
	resp, err := r.client.Media.UpdateBulkOperationJobItem(ctx, &mediapb.UpdateBulkOperationJobItemRequest{
		Context:       grpcdbshared.ToCommonRequestContext(rctx),
		JobId:         jobID,
		ResourceKind:  resourceKind,
		ResourceId:    resourceID,
		Status:        params.Status,
		ResultMessage: params.ResultMessage,
		ProcessedAt:   grpcdbshared.TimeToTsOptional(params.ProcessedAt),
	})
	if err != nil {
		return bulkjobentity.JobItem{}, grpcdbshared.MapGRPCError(err)
	}
	return mapBulkOperationJobItem(resp.GetItem())
}

func mapBulkOperationJob(item *mediapb.BulkOperationJob) (bulkjobentity.Job, error) {
	if item == nil {
		return bulkjobentity.Job{}, fmt.Errorf("missing bulk operation job in response")
	}
	out := bulkjobentity.Job{
		ID:              item.GetId(),
		OperationKind:   item.GetOperationKind(),
		ScopeKind:       item.GetScopeKind(),
		ScopeID:         item.GetScopeId(),
		CreatedByUserID: item.GetCreatedByUserId(),
		Status:          item.GetStatus(),
		StatusMessage:   item.GetStatusMessage(),
		RequestPayload:  item.GetRequestPayloadJson(),
		TotalItems:      item.GetTotalItems(),
		ProcessedItems:  item.GetProcessedItems(),
		SucceededItems:  item.GetSucceededItems(),
		FailedItems:     item.GetFailedItems(),
		StartedAt:       grpcdbshared.TsToTime(item.GetStartedAt()),
		CompletedAt:     grpcdbshared.TsToTime(item.GetCompletedAt()),
		CreatedAt:       grpcdbshared.TsToTime(item.GetCreatedAt()),
		UpdatedAt:       grpcdbshared.TsToTime(item.GetUpdatedAt()),
	}
	if len(item.GetItems()) > 0 {
		out.Items = make([]bulkjobentity.JobItem, 0, len(item.GetItems()))
		for _, current := range item.GetItems() {
			mapped, err := mapBulkOperationJobItem(current)
			if err != nil {
				return bulkjobentity.Job{}, err
			}
			out.Items = append(out.Items, mapped)
		}
	}
	return out, nil
}

func mapBulkOperationJobItem(item *mediapb.BulkOperationJobItem) (bulkjobentity.JobItem, error) {
	if item == nil {
		return bulkjobentity.JobItem{}, fmt.Errorf("missing bulk operation job item in response")
	}
	return bulkjobentity.JobItem{
		ID:            item.GetId(),
		JobID:         item.GetJobId(),
		ResourceKind:  item.GetResourceKind(),
		ResourceID:    item.GetResourceId(),
		Status:        item.GetStatus(),
		ResultMessage: item.GetResultMessage(),
		ProcessedAt:   grpcdbshared.TsToTime(item.GetProcessedAt()),
		CreatedAt:     grpcdbshared.TsToTime(item.GetCreatedAt()),
		UpdatedAt:     grpcdbshared.TsToTime(item.GetUpdatedAt()),
	}, nil
}
