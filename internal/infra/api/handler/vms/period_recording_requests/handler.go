package periodrecordingrequests

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	periodrecordingrequest "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/period_recording_request"
	domainpagination "github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	periodrecordingrequestrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/period_recording_request"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	vmsshared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (h Handler) PostV1VmsDvrDvrIdPeriodRecordingRequests(c *gin.Context, dvrId int64) {
	created := shared.ReplayCreatedResource(h.ctx.Deps.VmsUC.GetPeriodRecordingRequest)
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, body json.RawMessage) *middleware.HTTPError {
		var req openapi.PeriodRecordingRequestCreate
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return httpErr
		}
		if err := h.ctx.Deps.VmsUC.EnsureDvrCameraAccess(r.Context(), middleware.RequestContext(r), uint64(dvrId), []uint64{uint64(req.CameraId)}); err != nil {
			return middleware.MapError(err)
		}
		return created.AuthorizeReplay(r, body)
	}}
	h.ctx.ServeAuthJSON(c, "gateway.period_recording_requests.create", "replays.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.period_recording_requests.create", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				DvrID int64 `json:"dvr_id" valid:"required~must be greater than 0,positive"`
			}{DvrID: dvrId}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.PeriodRecordingRequestCreate
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := shared.ValidateStruct(struct {
				CameraID  int64 `json:"camera_id" valid:"required~must be greater than 0,positive"`
				StartTime any   `json:"start_time" valid:"required"`
				EndTime   any   `json:"end_time" valid:"required"`
			}{CameraID: req.CameraId, StartTime: req.StartTime, EndTime: req.EndTime}); httpErr != nil {
				return 0, nil, httpErr
			}

			item, err := h.ctx.Deps.VmsUC.CreatePeriodRecordingRequest(
				r.Context(),
				middleware.RequestContext(r),
				uint64(dvrId),
				uint64(req.CameraId),
				middleware.UserID(r),
				req.StartTime,
				req.EndTime,
			)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			if item.UserID != middleware.UserID(r) && !h.ctx.HasOptionalPermission(r, "replays.read") {
				return 0, nil, middleware.MapError(interfaces.ErrConflict)
			}
			return http.StatusCreated, openapi.PeriodRecordingRequestResponse{Data: toOpenAPI(item)}, nil
		}),
	)
}

// The reservation belongs to the interval, not a single browser or operator.
// The database serializes equivalent requests even when a response is lost.
func (h Handler) PostV1VmsDvrDvrIdTimelineRecoveries(c *gin.Context, dvrId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.timeline_recoveries.create", "replays.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if !h.ctx.HasOptionalPermission(r, "replays.read") || !h.ctx.HasOptionalPermission(r, "recordings.read") {
			return 0, nil, middleware.MapError(interfaces.ErrForbidden)
		}
		var req openapi.PeriodRecordingRequestCreate
		if err := shared.DecodeJSON(r.Body, &req); err != nil {
			return 0, nil, err
		}
		if dvrId <= 0 || req.CameraId <= 0 {
			return 0, nil, middleware.MapError(interfaces.ErrInvalidArgument)
		}
		item, err := h.ctx.Deps.VmsUC.CreateTimelineRecovery(r.Context(), middleware.RequestContext(r), uint64(dvrId), uint64(req.CameraId), middleware.UserID(r), req.StartTime, req.EndTime)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, openapi.PeriodRecordingRequestResponse{Data: toOpenAPI(item)}, nil
	})
}

func (h Handler) GetV1VmsPeriodRecordingRequests(c *gin.Context, params openapi.GetV1VmsPeriodRecordingRequestsParams) {
	h.ctx.ServeAuthJSON(c, "gateway.period_recording_requests.list", "replays.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var sort *string
		if params.Sort != nil {
			s := strings.TrimSpace(string(*params.Sort))
			sort = &s
		}
		var order *string
		if params.Order != nil {
			o := strings.TrimSpace(string(*params.Order))
			order = &o
		}
		var q *string
		if params.Q != nil {
			v := strings.TrimSpace(string(*params.Q))
			q = &v
		}
		p, httpErr := shared.PaginationFromParams(intPtr(params.Page), intPtr(params.PerPage), sort, order, q)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		if err := vmsshared.ValidateMediaWindowQuery(r.URL.Query()); err != nil {
			return 0, nil, err
		}
		filter := periodrecordingrequestrepo.ListFilter{Query: p.Query, From: params.From, To: params.To}
		if params.DvrId != nil {
			filter.DvrID = uint64(*params.DvrId)
		}
		if params.CameraId != nil {
			if *params.CameraId <= 0 {
				return 0, nil, middleware.MapError(interfaces.ErrInvalidArgument)
			}
			filter.CameraID = uint64(*params.CameraId)
		}
		if params.UserId != nil {
			filter.UserID = uint64(*params.UserId)
		}
		if params.Status != nil {
			filter.Status = strings.TrimSpace(string(*params.Status))
		}

		items, meta, err := h.ctx.Deps.VmsUC.ListPeriodRecordingRequests(r.Context(), middleware.RequestContext(r), p, filter)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.PeriodRecordingRequest, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPI(item))
		}

		return http.StatusOK, openapi.PeriodRecordingRequestListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) GetV1VmsPeriodRecordingRequestsRequestId(c *gin.Context, requestId int64) {
	h.ctx.ServeAuthJSON(c, "gateway.period_recording_requests.get", "replays.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			RequestID int64 `json:"request_id" valid:"required~must be greater than 0,positive"`
		}{RequestID: requestId}); httpErr != nil {
			return 0, nil, httpErr
		}

		item, err := h.ctx.Deps.VmsUC.GetPeriodRecordingRequest(r.Context(), middleware.RequestContext(r), uint64(requestId))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, openapi.PeriodRecordingRequestResponse{Data: toOpenAPI(item)}, nil
	})
}

func toOpenAPI(item periodrecordingrequest.PeriodRecordingRequest) openapi.PeriodRecordingRequest {
	out := openapi.PeriodRecordingRequest{
		Id:        int64(item.ID),
		DvrId:     int64(item.DvrID),
		CameraId:  int64(item.CameraID),
		UserId:    int64(item.UserID),
		StartTime: item.StartTime,
		EndTime:   item.EndTime,
		ReleaseAt: item.ReleaseAt,
		Status:    normalizeStatus(item.Status),
	}
	state := openapi.PeriodRecordingRequestMediaState(item.MediaState)
	switch state {
	case "not_started", "pending", "downloading", "converting", "available", "capture_failed", "conversion_failed", "removed", "review", "blocked":
	default:
		state = "unknown"
	}
	out.MediaState = &state
	if item.StatusMessage != "" {
		out.StatusMessage = &item.StatusMessage
	}
	if item.ReplaySessionID != 0 {
		v := int64(item.ReplaySessionID)
		out.ReplaySessionId = &v
	}
	return out
}

func normalizeStatus(value string) openapi.PeriodRecordingRequestStatus {
	switch value {
	case "scheduled":
		return openapi.PeriodRecordingRequestStatusScheduled
	case "processing":
		return openapi.PeriodRecordingRequestStatusProcessing
	case "completed":
		return openapi.PeriodRecordingRequestStatusCompleted
	case "failed":
		return openapi.PeriodRecordingRequestStatusFailed
	case "canceled":
		return openapi.PeriodRecordingRequestStatusCanceled
	default:
		return openapi.PeriodRecordingRequestStatusPending
	}
}

func intPtr[T ~int | ~int32 | ~int64](value *T) *int {
	if value == nil {
		return nil
	}
	v := int(*value)
	return &v
}

var _ = domainpagination.Meta{}
