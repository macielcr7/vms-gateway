package alert

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	devicehealthevententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_event"
	evententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/event"
	externalevententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/external_event"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	devicehealtheventrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/device_health_event"
	eventrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/event"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

type externalEventIngestRequestDTO struct {
	EventType string  `json:"event_type" valid:"required,stringlength(1|100)"`
	Severity  string  `json:"severity" valid:"required,in(low|medium|high|critical)"`
	Title     string  `json:"title" valid:"required,stringlength(1|255)"`
	Message   string  `json:"message" valid:"required,stringlength(1|2000)"`
	Source    string  `json:"source" valid:"required,stringlength(1|255)"`
	CameraID  *uint64 `json:"camera_id,omitempty" valid:"optional,positive"`
	DvrID     *uint64 `json:"dvr_id,omitempty" valid:"optional,positive"`
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (r *externalEventIngestRequestDTO) Normalize() {
	r.EventType = strings.TrimSpace(r.EventType)
	r.Severity = strings.TrimSpace(strings.ToLower(r.Severity))
	r.Title = strings.TrimSpace(r.Title)
	r.Message = strings.TrimSpace(r.Message)
	r.Source = strings.TrimSpace(r.Source)
}

func (h Handler) GetV1SystemAlerts(c *gin.Context, params openapi.GetV1SystemAlertsParams) {
	h.ctx.ServeAuthJSON(c, "system.alerts.list", "alerts.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		filter, httpErr := listFilterFromParams(params)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		items, err := h.ctx.Deps.SystemUC.ListAlerts(r.Context(), middleware.RequestContext(r), filter)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.SystemAlert, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPISystemAlert(item))
		}

		return http.StatusOK, openapi.SystemAlertListResponse{Items: out}, nil
	})
}

func (h Handler) GetV1SystemEvents(c *gin.Context, params openapi.GetV1SystemEventsParams) {
	h.ctx.ServeAuthJSON(c, "system.events.list", "alerts.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		filter, httpErr := listEventFilterFromParams(params)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		items, err := h.ctx.Deps.SystemUC.ListEvents(r.Context(), middleware.RequestContext(r), filter)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.SystemEvent, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPISystemEvent(item))
		}

		return http.StatusOK, openapi.SystemEventListResponse{Items: out}, nil
	})
}

func (h Handler) GetV1SystemEventsEventIdAcknowledgements(c *gin.Context, eventId int64) {
	h.ctx.ServeAuthJSON(c, "system.events.acknowledgements.list", "alerts.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := validateEventID(eventId); httpErr != nil {
			return 0, nil, httpErr
		}

		items, err := h.ctx.Deps.SystemUC.ListEventAcknowledgements(r.Context(), middleware.RequestContext(r), uint64(eventId))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.SystemEventAcknowledgement, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPISystemEventAcknowledgement(item))
		}

		return http.StatusOK, openapi.SystemEventAcknowledgementListResponse{Items: out}, nil
	})
}

func (h Handler) GetV1SystemDeviceHealthEvents(c *gin.Context, params openapi.GetV1SystemDeviceHealthEventsParams) {
	h.ctx.ServeAuthJSON(c, "system.device_health_events.list", "alerts.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		filter, httpErr := listDeviceHealthFilterFromParams(params)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		filter.IncludeAvailability = params.IncludeAvailability != nil && *params.IncludeAvailability
		page, err := h.ctx.Deps.SystemUC.ListDeviceHealthEvents(r.Context(), middleware.RequestContext(r), filter)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.SystemDeviceHealthEvent, 0, len(page.Items))
		for _, item := range page.Items {
			out = append(out, toOpenAPISystemDeviceHealthEvent(item))
		}

		resp := openapi.SystemDeviceHealthEventListResponse{Items: out}
		if a := page.Availability; a != nil {
			resp.Availability = &openapi.DeviceAvailability{IncidentCount: int64(a.IncidentCount), RepeatCount: int64(a.RepeatCount), ResolvedCount: int64(a.ResolvedCount), MeanResolutionSeconds: a.MeanResolutionSeconds, LastFailureAt: a.LastFailureAt, LastResolutionAt: a.LastResolutionAt}
			if filter.ResourceType == "camera" {
				summary := resp.Availability
				summary.SampleCount = int64Ptr(int64(a.SampleCount))
				summary.ValidSampleCount = int64Ptr(int64(a.ValidSampleCount))
				summary.NoVideoCount = int64Ptr(int64(a.NoVideoCount))
				summary.FrozenCount = int64Ptr(int64(a.FrozenCount))
				summary.DroppedPackets = int64Ptr(int64(a.DroppedPackets))
				summary.QualityPartial = &a.QualityPartial
				if a.SampleCount > 0 {
					summary.SampledAvailabilityPercent = a.SampledAvailabilityPercent
				}
			}
		}
		return http.StatusOK, resp, nil
	})
}

func (h Handler) GetV1SystemDeviceHealthEventsExport(c *gin.Context, params openapi.GetV1SystemDeviceHealthEventsExportParams) {
	handler := h.ctx.Mw.WrapAuth("system.device_health_events.export", "alerts.read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filter, httpErr := listDeviceHealthFilterFromExportParams(params)
		if httpErr != nil {
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		payload, err := h.ctx.Deps.SystemUC.ExportDeviceHealthEventsCSV(r.Context(), middleware.RequestContext(r), filter)
		if err != nil {
			mapped := middleware.MapError(err)
			middleware.WriteError(w, mapped.Status, mapped.Code, mapped.Message, mapped.Details)
			return
		}

		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", buildDeviceHealthExportFilename(filter)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	handler.ServeHTTP(c.Writer, c.Request)
}

func (h Handler) PostV1SystemAlertsAlertIdAcknowledge(c *gin.Context, alertId int64) {
	h.ctx.ServeAuthJSON(c, "system.alerts.acknowledge", "alerts.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.alerts.acknowledge", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := validateAlertID(alertId); httpErr != nil {
				return 0, nil, httpErr
			}

			item, updated, err := h.ctx.Deps.SystemUC.AcknowledgeAlert(r.Context(), middleware.RequestContext(r), uint64(alertId))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.SystemAlertMutationResponse{
				Data:    toOpenAPISystemAlert(item),
				Updated: updated,
			}, nil
		}),
	)
}

func (h Handler) PostV1SystemEventsEventIdAcknowledge(c *gin.Context, eventId int64) {
	h.ctx.ServeAuthJSON(c, "system.events.acknowledge", "alerts.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.events.acknowledge", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := validateEventID(eventId); httpErr != nil {
				return 0, nil, httpErr
			}

			item, updated, err := h.ctx.Deps.SystemUC.AcknowledgeEvent(r.Context(), middleware.RequestContext(r), uint64(eventId))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.SystemEventMutationResponse{
				Data:    toOpenAPISystemEvent(item),
				Updated: updated,
			}, nil
		}),
	)
}

func (h Handler) PostV1SystemAlertsAlertIdResolve(c *gin.Context, alertId int64) {
	h.ctx.ServeAuthJSON(c, "system.alerts.resolve", "alerts.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.alerts.resolve", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := validateAlertID(alertId); httpErr != nil {
				return 0, nil, httpErr
			}

			item, updated, err := h.ctx.Deps.SystemUC.ResolveAlert(r.Context(), middleware.RequestContext(r), uint64(alertId))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.SystemAlertMutationResponse{
				Data:    toOpenAPISystemAlert(item),
				Updated: updated,
			}, nil
		}),
	)
}

func (h Handler) PostV1SystemEventsEventIdResolve(c *gin.Context, eventId int64) {
	h.ctx.ServeAuthJSON(c, "system.events.resolve", "alerts.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.events.resolve", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := validateEventID(eventId); httpErr != nil {
				return 0, nil, httpErr
			}

			item, updated, err := h.ctx.Deps.SystemUC.ResolveEvent(r.Context(), middleware.RequestContext(r), uint64(eventId))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.SystemEventMutationResponse{
				Data:    toOpenAPISystemEvent(item),
				Updated: updated,
			}, nil
		}),
	)
}

func (h Handler) PostV1SystemExternalEvents(c *gin.Context) {
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, _ json.RawMessage) *middleware.HTTPError {
		var req externalEventIngestRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return httpErr
		}
		_, _, httpErr := h.resolveExternalEventResource(r.Context(), middleware.RequestContext(r), req)
		return httpErr
	}}
	h.ctx.ServeAuthJSON(c, "system.external_events.ingest", "alerts.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.external_events.ingest", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			rawBody, err := io.ReadAll(r.Body)
			if err != nil {
				return 0, nil, shared.InvalidJSONError()
			}

			var req externalEventIngestRequestDTO
			if err := json.Unmarshal(rawBody, &req); err != nil {
				return 0, nil, shared.InvalidJSONError()
			}
			if httpErr := shared.ValidateStruct(&req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := validateExternalEventResourceSelection(req); httpErr != nil {
				return 0, nil, httpErr
			}

			rctx := middleware.RequestContext(r)
			resourceType, resourceID, httpErr := h.resolveExternalEventResource(r.Context(), rctx, req)
			if httpErr != nil {
				return 0, nil, httpErr
			}

			item, deduplicated, err := h.ctx.Deps.SystemUC.UpsertAlert(r.Context(), rctx, alertrepo.UpsertInput{
				AlertType:    req.EventType,
				Severity:     alertSeverityFromRaw(req.Severity),
				Title:        req.Title,
				Message:      req.Message,
				Source:       req.Source,
				ResourceType: resourceType,
				ResourceID:   resourceID,
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			recorded, err := h.ctx.Deps.SystemUC.RecordExternalEvent(r.Context(), rctx, externalevententity.RecordInput{
				AlertID:        item.ID,
				EventType:      req.EventType,
				Severity:       alertSeverityFromRaw(req.Severity),
				Title:          req.Title,
				Message:        req.Message,
				Source:         req.Source,
				ResourceType:   resourceType,
				ResourceID:     resourceID,
				Deduplicated:   deduplicated,
				RawPayloadJSON: string(rawBody),
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.ExternalEventIngestResponse{
				Data:            toOpenAPISystemAlert(item),
				Deduplicated:    deduplicated,
				ExternalEventId: int64Ptr(int64(recorded.ID)),
			}, nil
		}),
	)
}

func listFilterFromParams(params openapi.GetV1SystemAlertsParams) (alertrepo.ListFilter, *middleware.HTTPError) {
	filter := alertrepo.ListFilter{
		Resolved:     params.Resolved,
		Acknowledged: params.Acknowledged,
		Limit:        100,
	}
	if params.Severity != nil {
		parsed := alertSeverityFromOpenAPI(*params.Severity)
		filter.Severity = &parsed
	}
	if params.Source != nil {
		filter.Source = params.Source
	}
	if params.AlertType != nil {
		filter.AlertType = params.AlertType
	}
	if params.Limit != nil {
		if httpErr := shared.ValidateStruct(struct {
			Limit int `json:"limit" valid:"required~must be greater than 0,positive"`
		}{Limit: *params.Limit}); httpErr != nil {
			return alertrepo.ListFilter{}, httpErr
		}
		filter.Limit = uint32(*params.Limit)
	}
	if params.Offset != nil {
		if httpErr := shared.ValidateStruct(struct {
			Offset int `json:"offset" valid:"range(0|2147483647)"`
		}{Offset: *params.Offset}); httpErr != nil {
			return alertrepo.ListFilter{}, httpErr
		}
		filter.Offset = uint32(*params.Offset)
	}
	if params.ResourceType != nil {
		filter.ResourceType = params.ResourceType
	}
	if params.ResourceId != nil {
		value := uint64(*params.ResourceId)
		filter.ResourceID = &value
	}
	return filter, nil
}

func listEventFilterFromParams(params openapi.GetV1SystemEventsParams) (eventrepo.ListFilter, *middleware.HTTPError) {
	filter := eventrepo.ListFilter{
		Resolved:     params.Resolved,
		Acknowledged: params.Acknowledged,
		Limit:        100,
	}
	if params.State != nil {
		parsed := eventStateFromOpenAPI(*params.State)
		filter.State = &parsed
	}
	if params.Severity != nil {
		parsed := alertSeverityFromOpenAPI(*params.Severity)
		filter.Severity = &parsed
	}
	if params.Source != nil {
		filter.Source = params.Source
	}
	if params.EventType != nil {
		filter.EventType = params.EventType
	}
	if params.Limit != nil {
		if httpErr := shared.ValidateStruct(struct {
			Limit int `json:"limit" valid:"required~must be greater than 0,positive"`
		}{Limit: *params.Limit}); httpErr != nil {
			return eventrepo.ListFilter{}, httpErr
		}
		filter.Limit = uint32(*params.Limit)
	}
	if params.Offset != nil {
		if httpErr := shared.ValidateStruct(struct {
			Offset int `json:"offset" valid:"range(0|2147483647)"`
		}{Offset: *params.Offset}); httpErr != nil {
			return eventrepo.ListFilter{}, httpErr
		}
		filter.Offset = uint32(*params.Offset)
	}
	if params.ResourceType != nil {
		filter.ResourceType = params.ResourceType
	}
	if params.ResourceId != nil {
		value := uint64(*params.ResourceId)
		filter.ResourceID = &value
	}
	return filter, nil
}

func listDeviceHealthFilterFromParams(params openapi.GetV1SystemDeviceHealthEventsParams) (devicehealtheventrepo.ListFilter, *middleware.HTTPError) {
	filter := devicehealtheventrepo.ListFilter{
		ResourceType: params.ResourceType,
		ResourceID:   uint64(params.ResourceId),
		Limit:        100,
	}
	if httpErr := shared.ValidateStruct(struct {
		ResourceType string `json:"resource_type" valid:"required,stringlength(1|50)"`
		ResourceID   int64  `json:"resource_id" valid:"required~must be greater than 0,positive"`
	}{ResourceType: params.ResourceType, ResourceID: params.ResourceId}); httpErr != nil {
		return devicehealtheventrepo.ListFilter{}, httpErr
	}
	if params.Severity != nil {
		parsed := alertSeverityFromOpenAPI(*params.Severity)
		filter.Severity = &parsed
	}
	if params.State != nil {
		parsed := devicehealthevententity.State(strings.ToLower(strings.TrimSpace(string(*params.State))))
		filter.State = &parsed
	}
	if params.EventType != nil {
		parsed := devicehealthevententity.EventType(strings.ToLower(strings.TrimSpace(string(*params.EventType))))
		filter.EventType = &parsed
	}
	if params.StartAt != nil {
		value := params.StartAt.UTC()
		filter.StartAt = &value
	}
	if params.EndAt != nil {
		value := params.EndAt.UTC()
		filter.EndAt = &value
	}
	if params.Limit != nil {
		if httpErr := shared.ValidateStruct(struct {
			Limit int `json:"limit" valid:"required~must be greater than 0,positive"`
		}{Limit: *params.Limit}); httpErr != nil {
			return devicehealtheventrepo.ListFilter{}, httpErr
		}
		filter.Limit = uint32(*params.Limit)
	}
	if params.Offset != nil {
		if httpErr := shared.ValidateStruct(struct {
			Offset int `json:"offset" valid:"range(0|2147483647)"`
		}{Offset: *params.Offset}); httpErr != nil {
			return devicehealtheventrepo.ListFilter{}, httpErr
		}
		filter.Offset = uint32(*params.Offset)
	}
	if filter.StartAt != nil && filter.EndAt != nil && filter.EndAt.Before(*filter.StartAt) {
		return devicehealtheventrepo.ListFilter{}, shared.ValidationFailed([]shared.ValidationDetail{
			{Field: "end_at", Message: "must be greater than or equal to start_at"},
		})
	}
	return filter, nil
}

func listDeviceHealthFilterFromExportParams(params openapi.GetV1SystemDeviceHealthEventsExportParams) (devicehealtheventrepo.ListFilter, *middleware.HTTPError) {
	filter := devicehealtheventrepo.ListFilter{
		ResourceType: params.ResourceType,
		ResourceID:   uint64(params.ResourceId),
	}
	if httpErr := shared.ValidateStruct(struct {
		ResourceType string `json:"resource_type" valid:"required,stringlength(1|50)"`
		ResourceID   int64  `json:"resource_id" valid:"required~must be greater than 0,positive"`
	}{ResourceType: params.ResourceType, ResourceID: params.ResourceId}); httpErr != nil {
		return devicehealtheventrepo.ListFilter{}, httpErr
	}
	if params.Severity != nil {
		parsed := alertSeverityFromOpenAPI(*params.Severity)
		filter.Severity = &parsed
	}
	if params.State != nil {
		parsed := devicehealthevententity.State(strings.ToLower(strings.TrimSpace(string(*params.State))))
		filter.State = &parsed
	}
	if params.EventType != nil {
		parsed := devicehealthevententity.EventType(strings.ToLower(strings.TrimSpace(string(*params.EventType))))
		filter.EventType = &parsed
	}
	if params.StartAt != nil {
		value := params.StartAt.UTC()
		filter.StartAt = &value
	}
	if params.EndAt != nil {
		value := params.EndAt.UTC()
		filter.EndAt = &value
	}
	if filter.StartAt != nil && filter.EndAt != nil && filter.EndAt.Before(*filter.StartAt) {
		return devicehealtheventrepo.ListFilter{}, shared.ValidationFailed([]shared.ValidationDetail{
			{Field: "end_at", Message: "must be greater than or equal to start_at"},
		})
	}
	return filter, nil
}

func buildDeviceHealthExportFilename(filter devicehealtheventrepo.ListFilter) string {
	resourceType := strings.TrimSpace(filter.ResourceType)
	if resourceType == "" {
		resourceType = "device"
	}

	suffixes := []string{
		resourceType,
		fmt.Sprintf("%d", filter.ResourceID),
	}
	if filter.EventType != nil {
		suffixes = append(suffixes, "event-"+string(*filter.EventType))
	}
	if filter.State != nil {
		suffixes = append(suffixes, "state-"+string(*filter.State))
	}
	if filter.Severity != nil {
		suffixes = append(suffixes, "severity-"+string(*filter.Severity))
	}

	return fmt.Sprintf("device-health-%s-%s.csv", strings.Join(suffixes, "-"), time.Now().UTC().Format("20060102T150405Z"))
}

func validateAlertID(alertID int64) *middleware.HTTPError {
	return shared.ValidateStruct(struct {
		AlertID int64 `json:"alert_id" valid:"required~must be greater than 0,positive"`
	}{AlertID: alertID})
}

func validateEventID(eventID int64) *middleware.HTTPError {
	return shared.ValidateStruct(struct {
		EventID int64 `json:"event_id" valid:"required~must be greater than 0,positive"`
	}{EventID: eventID})
}

func validateExternalEventResourceSelection(req externalEventIngestRequestDTO) *middleware.HTTPError {
	if req.CameraID != nil && req.DvrID != nil {
		return shared.ValidationFailed([]shared.ValidationDetail{
			{Field: "camera_id", Message: "cannot be used together with dvr_id"},
			{Field: "dvr_id", Message: "cannot be used together with camera_id"},
		})
	}
	return nil
}

func (h Handler) resolveExternalEventResource(ctx context.Context, rctx requestcontext.RequestContext, req externalEventIngestRequestDTO) (*string, *uint64, *middleware.HTTPError) {
	switch {
	case req.CameraID != nil:
		if _, err := h.ctx.Deps.CatalogUC.GetCamera(ctx, rctx, *req.CameraID); err != nil {
			return nil, nil, middleware.MapError(err)
		}
		resourceType := "camera"
		resourceID := *req.CameraID
		return &resourceType, &resourceID, nil
	case req.DvrID != nil:
		if _, err := h.ctx.Deps.CatalogUC.GetDvr(ctx, rctx, *req.DvrID); err != nil {
			return nil, nil, middleware.MapError(err)
		}
		resourceType := "dvr"
		resourceID := *req.DvrID
		return &resourceType, &resourceID, nil
	default:
		return nil, nil, nil
	}
}

func alertSeverityFromOpenAPI(value openapi.SystemAlertSeverity) alertentity.Severity {
	switch value {
	case openapi.Low:
		return alertentity.SeverityLow
	case openapi.Medium:
		return alertentity.SeverityMedium
	case openapi.High:
		return alertentity.SeverityHigh
	case openapi.Critical:
		return alertentity.SeverityCritical
	default:
		return ""
	}
}

func alertSeverityFromRaw(value string) alertentity.Severity {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "low":
		return alertentity.SeverityLow
	case "medium":
		return alertentity.SeverityMedium
	case "high":
		return alertentity.SeverityHigh
	case "critical":
		return alertentity.SeverityCritical
	default:
		return ""
	}
}

func int64Ptr(value int64) *int64 {
	return &value
}

func eventStateFromOpenAPI(value openapi.SystemEventState) evententity.State {
	switch value {
	case openapi.SystemEventState("acknowledged"):
		return evententity.StateAcknowledged
	case openapi.SystemEventState("resolved"):
		return evententity.StateResolved
	default:
		return evententity.StateNew
	}
}
