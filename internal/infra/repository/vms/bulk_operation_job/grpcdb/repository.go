package grpcdb

import (
	"context"
	"errors"
	"fmt"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/protobuf/proto"
)

const (
	maxInlineJobBytes = 4 * 1024 * 1024
	maxInlineJobItems = 20_000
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
		SummaryOnly:        true,
	})
	if err != nil {
		return bulkjobentity.Job{}, grpcdbshared.MapGRPCError(err)
	}
	return r.jobResponse(ctx, rctx, resp.GetJob(), params.IncludeItems)
}

func (r *Repository) GetBulkOperationJob(ctx context.Context, rctx requestcontext.RequestContext, jobID uint64) (bulkjobentity.Job, error) {
	return r.getBulkOperationJob(ctx, rctx, jobID, true)
}

func (r *Repository) GetBulkOperationJobSummary(ctx context.Context, rctx requestcontext.RequestContext, jobID uint64) (bulkjobentity.Job, error) {
	return r.getBulkOperationJob(ctx, rctx, jobID, false)
}

func (r *Repository) getBulkOperationJob(ctx context.Context, rctx requestcontext.RequestContext, jobID uint64, includeItems bool) (bulkjobentity.Job, error) {
	resp, err := r.client.Media.GetBulkOperationJob(ctx, &mediapb.GetBulkOperationJobRequest{
		Context:     grpcdbshared.ToCommonRequestContext(rctx),
		JobId:       jobID,
		SummaryOnly: true,
	})
	if err != nil {
		return bulkjobentity.Job{}, grpcdbshared.MapGRPCError(err)
	}
	return r.jobResponse(ctx, rctx, resp.GetJob(), includeItems)
}

func (r *Repository) ListBulkOperationJobItems(ctx context.Context, rctx requestcontext.RequestContext, jobID, afterItemID uint64, limit uint32) (bulkjobrepo.ItemPage, error) {
	page, _, err := r.listItems(ctx, rctx, jobID, afterItemID, limit)
	return page, err
}

func (r *Repository) listItems(ctx context.Context, rctx requestcontext.RequestContext, jobID, afterItemID uint64, limit uint32) (bulkjobrepo.ItemPage, int, error) {
	resp, err := r.client.Media.ListBulkOperationJobItems(ctx, &mediapb.ListBulkOperationJobItemsRequest{
		Context:     grpcdbshared.ToCommonRequestContext(rctx),
		JobId:       jobID,
		AfterItemId: afterItemID,
		Limit:       limit,
	})
	if err != nil {
		return bulkjobrepo.ItemPage{}, 0, grpcdbshared.MapGRPCError(err)
	}
	items := make([]bulkjobentity.JobItem, 0, len(resp.GetItems()))
	lastID := afterItemID
	for _, item := range resp.GetItems() {
		mapped, err := mapBulkOperationJobItem(item)
		if err != nil {
			return bulkjobrepo.ItemPage{}, 0, err
		}
		if mapped.ID <= lastID || mapped.JobID != jobID {
			return bulkjobrepo.ItemPage{}, 0, fmt.Errorf("invalid bulk operation job item order or job ID")
		}
		items = append(items, mapped)
		lastID = mapped.ID
	}
	next := resp.GetNextAfterItemId()
	if next != 0 && (next != lastID || len(items) == 0) {
		return bulkjobrepo.ItemPage{}, 0, fmt.Errorf("invalid bulk operation job item cursor")
	}
	inlineBytes := proto.Size(&mediapb.BulkOperationJob{Items: resp.GetItems()})
	return bulkjobrepo.ItemPage{Items: items, NextAfterItemID: next}, inlineBytes, nil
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
		SummaryOnly:    true,
	})
	if err != nil {
		return bulkjobentity.Job{}, grpcdbshared.MapGRPCError(err)
	}
	return r.jobResponse(ctx, rctx, resp.GetJob(), params.IncludeItems)
}

func (r *Repository) jobResponse(ctx context.Context, rctx requestcontext.RequestContext, item *mediapb.BulkOperationJob, includeItems bool) (bulkjobentity.Job, error) {
	job, err := mapBulkOperationJob(item)
	if err != nil {
		return bulkjobentity.Job{}, err
	}
	if !includeItems {
		job.Items = nil
		return job, nil
	}
	// A Database replica from before summary_only may still return inline items.
	if len(job.Items) != 0 {
		return job, nil
	}
	used := proto.Size(item) + 5 // Tag and length for the job response wrapper.
	var afterID uint64
	for {
		page, pageBytes, err := r.listItems(ctx, rctx, job.ID, afterID, 50)
		if err != nil {
			if errors.Is(err, interfaces.ErrNotImplemented) && afterID == 0 && job.TotalItems == 0 {
				return job, nil
			}
			return bulkjobentity.Job{}, err
		}
		used += pageBytes
		if used > maxInlineJobBytes || len(job.Items)+len(page.Items) > maxInlineJobItems {
			job.Items = nil
			job.ItemsPaginated = true
			return job, nil
		}
		job.Items = append(job.Items, page.Items...)
		if page.NextAfterItemID == 0 {
			return job, nil
		}
		afterID = page.NextAfterItemID
	}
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
