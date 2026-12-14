package bulk_operation_jobs

import (
	"net/http"

	"github.com/gin-gonic/gin"

	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (h Handler) GetV1VmsBulkOperationJobs(c *gin.Context, params openapi.GetV1VmsBulkOperationJobsParams) {
	h.ctx.ServeAuthJSON(c, "gateway.bulk_operation_jobs.list", "cameras.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		p, httpErr := shared.PaginationFromParams(params.Page, params.PerPage, stringEnumPtr(params.Sort), stringEnumPtr(params.Order), params.Q)
		if httpErr != nil {
			return 0, nil, httpErr
		}
		items, meta, err := h.ctx.Deps.VmsUC.ListBulkOperationJobs(r.Context(), middleware.RequestContext(r), bulkjobrepo.ListFilter{
			OperationKind:   stringValue(params.OperationKind),
			ScopeKind:       stringValue(params.ScopeKind),
			ScopeID:         uint64Value(params.ScopeId),
			Status:          stringValue(params.Status),
			CreatedByUserID: uint64Value(params.CreatedByUserId),
			Query:           stringValue(params.Q),
		}, p)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		out := make([]openapi.BulkOperationJob, 0, len(items))
		for _, item := range items {
			out = append(out, ToOpenAPIBulkOperationJob(item))
		}
		return http.StatusOK, openapi.BulkOperationJobListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) GetV1VmsBulkOperationJobsJobId(c *gin.Context, jobId int64, params openapi.GetV1VmsBulkOperationJobsJobIdParams) {
	h.ctx.ServeAuthJSON(c, "gateway.bulk_operation_jobs.get", "cameras.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if jobId <= 0 {
			return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "job_id must be greater than 0"}
		}
		item, err := h.ctx.Deps.VmsUC.GetBulkOperationJob(r.Context(), middleware.RequestContext(r), uint64(jobId), params.SummaryOnly != nil && *params.SummaryOnly)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, openapi.BulkOperationJobResponse{Data: ToOpenAPIBulkOperationJob(item)}, nil
	})
}

func (h Handler) GetV1VmsBulkOperationJobsJobIdItems(c *gin.Context, jobId int64, params openapi.GetV1VmsBulkOperationJobsJobIdItemsParams) {
	h.ctx.ServeAuthJSON(c, "gateway.bulk_operation_jobs.items", "cameras.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if jobId <= 0 {
			return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "job_id must be greater than 0"}
		}
		var limit uint32
		if params.Limit != nil {
			if *params.Limit < 1 || *params.Limit > 50 {
				return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "limit must be between 1 and 50"}
			}
			limit = uint32(*params.Limit)
		}
		page, err := h.ctx.Deps.VmsUC.ListBulkOperationJobItems(r.Context(), middleware.RequestContext(r), uint64(jobId), uint64Value(params.AfterItemId), limit)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		out := openapi.BulkOperationJobItemPage{Items: make([]openapi.BulkOperationJobItem, 0, len(page.Items))}
		for _, item := range page.Items {
			out.Items = append(out.Items, toOpenAPIBulkOperationJobItem(item))
		}
		if page.NextAfterItemID != 0 {
			cursor := int64(page.NextAfterItemID)
			out.NextAfterItemId = &cursor
		}
		return http.StatusOK, out, nil
	})
}

func ToOpenAPIBulkOperationJob(item bulkjobentity.Job) openapi.BulkOperationJob {
	out := openapi.BulkOperationJob{
		Id:              int64(item.ID),
		OperationKind:   item.OperationKind,
		ScopeKind:       item.ScopeKind,
		ScopeId:         int64(item.ScopeID),
		CreatedByUserId: int64(item.CreatedByUserID),
		Status:          openapi.BulkOperationJobStatus(item.Status),
		TotalItems:      int(item.TotalItems),
		ProcessedItems:  int(item.ProcessedItems),
		SucceededItems:  int(item.SucceededItems),
		FailedItems:     int(item.FailedItems),
		CreatedAt:       item.CreatedAt,
		UpdatedAt:       item.UpdatedAt,
	}
	if item.StatusMessage != "" {
		out.StatusMessage = &item.StatusMessage
	}
	if item.RequestPayload != "" {
		out.RequestPayloadJson = &item.RequestPayload
	}
	if !item.StartedAt.IsZero() {
		out.StartedAt = &item.StartedAt
	}
	if !item.CompletedAt.IsZero() {
		out.CompletedAt = &item.CompletedAt
	}
	if len(item.Items) > 0 {
		items := make([]openapi.BulkOperationJobItem, 0, len(item.Items))
		for _, current := range item.Items {
			items = append(items, toOpenAPIBulkOperationJobItem(current))
		}
		out.Items = &items
	}
	if item.ItemsPaginated {
		out.ItemsPaginated = &item.ItemsPaginated
	}
	return out
}

func toOpenAPIBulkOperationJobItem(item bulkjobentity.JobItem) openapi.BulkOperationJobItem {
	out := openapi.BulkOperationJobItem{
		Id:           int64(item.ID),
		JobId:        int64(item.JobID),
		ResourceKind: item.ResourceKind,
		ResourceId:   int64(item.ResourceID),
		Status:       openapi.BulkOperationJobItemStatus(item.Status),
		CreatedAt:    item.CreatedAt,
		UpdatedAt:    item.UpdatedAt,
	}
	if item.ResultMessage != "" {
		out.ResultMessage = &item.ResultMessage
	}
	if !item.ProcessedAt.IsZero() {
		out.ProcessedAt = &item.ProcessedAt
	}
	return out
}

func stringEnumPtr[T ~string](value *T) *string {
	if value == nil {
		return nil
	}
	normalized := string(*value)
	return &normalized
}

func stringValue[T ~string](value *T) string {
	if value == nil {
		return ""
	}
	return string(*value)
}

func uint64Value(value *int64) uint64 {
	if value == nil || *value <= 0 {
		return 0
	}
	return uint64(*value)
}
