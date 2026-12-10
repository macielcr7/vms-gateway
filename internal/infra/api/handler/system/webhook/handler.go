package webhook

import (
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	webhookentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/webhook"
	webhookrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/webhook"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

type upsertRequestDTO struct {
	Name                string  `json:"name" valid:"required,stringlength(1|120)"`
	Description         *string `json:"description,omitempty" valid:"optional,stringlength(0|255)"`
	URL                 string  `json:"url" valid:"required,stringlength(1|2048)"`
	Status              string  `json:"status" valid:"required,in(active|inactive)"`
	MinSeverity         string  `json:"min_severity" valid:"required,in(low|medium|high|critical)"`
	TimeoutSeconds      int     `json:"timeout_seconds" valid:"required,range(1|30)"`
	RetryMaxAttempts    int     `json:"retry_max_attempts" valid:"range(0|5)"`
	RetryBackoffSeconds int     `json:"retry_backoff_seconds" valid:"range(1|300)"`
	BearerToken         *string `json:"bearer_token,omitempty" valid:"optional,stringlength(0|1024)"`
	ClearBearerToken    bool    `json:"clear_bearer_token,omitempty"`
	Secret              *string `json:"secret,omitempty" valid:"optional,stringlength(0|255)"`
	ClearSecret         bool    `json:"clear_secret,omitempty"`
}

type testRequestDTO struct {
	Mode     string `json:"mode" valid:"in(manual|alert_opened)"`
	Severity string `json:"severity,omitempty" valid:"optional,in(low|medium|high|critical)"`
	Title    string `json:"title,omitempty" valid:"optional,stringlength(0|120)"`
	Message  string `json:"message,omitempty" valid:"optional,stringlength(0|255)"`
	Source   string `json:"source,omitempty" valid:"optional,stringlength(0|120)"`
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (r *upsertRequestDTO) Normalize() {
	r.Name = strings.TrimSpace(r.Name)
	r.URL = strings.TrimSpace(r.URL)
	r.Status = strings.TrimSpace(strings.ToLower(r.Status))
	r.MinSeverity = strings.TrimSpace(strings.ToLower(r.MinSeverity))
	if r.RetryBackoffSeconds == 0 {
		r.RetryBackoffSeconds = 5
	}
	if r.Description != nil {
		value := strings.TrimSpace(*r.Description)
		r.Description = &value
	}
	if r.BearerToken != nil {
		value := strings.TrimSpace(*r.BearerToken)
		r.BearerToken = &value
	}
	if r.Secret != nil {
		value := strings.TrimSpace(*r.Secret)
		r.Secret = &value
	}
}

func (r *testRequestDTO) Normalize() {
	r.Mode = strings.TrimSpace(strings.ToLower(r.Mode))
	r.Severity = strings.TrimSpace(strings.ToLower(r.Severity))
	r.Title = strings.TrimSpace(r.Title)
	r.Message = strings.TrimSpace(r.Message)
	r.Source = strings.TrimSpace(r.Source)
}

func (h Handler) GetV1SystemWebhooks(c *gin.Context, params openapi.GetV1SystemWebhooksParams) {
	h.ctx.ServeAuthJSON(c, "system.webhooks.list", "system_webhooks.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		filter, httpErr := listEndpointsFilterFromParams(params)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		items, err := h.ctx.Deps.SystemUC.ListWebhookEndpoints(r.Context(), middleware.RequestContext(r), filter)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.SystemWebhookEndpoint, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPIEndpoint(item))
		}
		return http.StatusOK, openapi.SystemWebhookEndpointListResponse{Items: out}, nil
	})
}

func (h Handler) PostV1SystemWebhooks(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.webhooks.create", "system_webhooks.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.webhooks.create", func(r *http.Request) (int, any, *middleware.HTTPError) {
			input, httpErr := decodeUpsertRequest(r)
			if httpErr != nil {
				return 0, nil, httpErr
			}

			item, err := h.ctx.Deps.SystemUC.CreateWebhookEndpoint(r.Context(), middleware.RequestContext(r), input)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusCreated, openapi.SystemWebhookEndpointResponse{Data: toOpenAPIEndpoint(item)}, nil
		}),
	)
}

func (h Handler) PatchV1SystemWebhooksEndpointId(c *gin.Context, endpointId int64) {
	h.ctx.ServeAuthJSON(c, "system.webhooks.update", "system_webhooks.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.webhooks.update", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if endpointId <= 0 {
				return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "invalid_path", Message: "endpoint_id must be > 0"}
			}
			input, httpErr := decodeUpsertRequest(r)
			if httpErr != nil {
				return 0, nil, httpErr
			}

			item, err := h.ctx.Deps.SystemUC.UpdateWebhookEndpoint(r.Context(), middleware.RequestContext(r), uint64(endpointId), input)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, openapi.SystemWebhookEndpointResponse{Data: toOpenAPIEndpoint(item)}, nil
		}),
	)
}

func (h Handler) DeleteV1SystemWebhooksEndpointId(c *gin.Context, endpointId int64) {
	h.ctx.ServeAuthJSON(c, "system.webhooks.delete", "system_webhooks.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.webhooks.delete", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if endpointId <= 0 {
				return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "invalid_path", Message: "endpoint_id must be > 0"}
			}
			deleted, err := h.ctx.Deps.SystemUC.DeleteWebhookEndpoint(r.Context(), middleware.RequestContext(r), uint64(endpointId))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			if !deleted {
				return 0, nil, &middleware.HTTPError{Status: http.StatusNotFound, Code: "not_found", Message: "webhook endpoint not found"}
			}
			return http.StatusNoContent, nil, nil
		}),
	)
}

func (h Handler) GetV1SystemWebhooksDeliveries(c *gin.Context, params openapi.GetV1SystemWebhooksDeliveriesParams) {
	h.ctx.ServeAuthJSON(c, "system.webhooks.deliveries.list", "system_webhooks.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		filter, httpErr := listDeliveriesFilterFromParams(params)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		items, err := h.ctx.Deps.SystemUC.ListWebhookDeliveries(r.Context(), middleware.RequestContext(r), filter)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.SystemWebhookDelivery, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPIDelivery(item))
		}
		return http.StatusOK, openapi.SystemWebhookDeliveryListResponse{Items: out}, nil
	})
}

func (h Handler) PostV1SystemWebhooksEndpointIdTest(c *gin.Context, endpointId int64) {
	h.ctx.ServeAuthJSON(c, "system.webhooks.test", "system_webhooks.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.webhooks.test", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if endpointId <= 0 {
				return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "invalid_path", Message: "endpoint_id must be > 0"}
			}

			input, httpErr := decodeTestRequest(r)
			if httpErr != nil {
				return 0, nil, httpErr
			}

			item, err := h.ctx.Deps.SystemUC.TestWebhookEndpoint(r.Context(), middleware.RequestContext(r), uint64(endpointId), input)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, toOpenAPIDeliveryResponse(item), nil
		}),
	)
}

func (h Handler) PostV1SystemWebhooksDeliveriesDeliveryIdRetry(c *gin.Context, deliveryId int64) {
	h.ctx.ServeAuthJSON(c, "system.webhooks.retry", "system_webhooks.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.webhooks.retry", func(r *http.Request) (int, any, *middleware.HTTPError) {
			if deliveryId <= 0 {
				return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "invalid_path", Message: "delivery_id must be > 0"}
			}

			item, err := h.ctx.Deps.SystemUC.RetryWebhookDelivery(r.Context(), middleware.RequestContext(r), uint64(deliveryId))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, toOpenAPIDeliveryResponse(item), nil
		}),
	)
}

func decodeUpsertRequest(r *http.Request) (webhookentity.EndpointInput, *middleware.HTTPError) {
	var req upsertRequestDTO
	if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
		return webhookentity.EndpointInput{}, httpErr
	}
	req.Normalize()
	if httpErr := shared.ValidateStruct(&req); httpErr != nil {
		return webhookentity.EndpointInput{}, httpErr
	}
	return webhookentity.EndpointInput{
		Name:                req.Name,
		Description:         req.Description,
		URL:                 req.URL,
		Status:              webhookentity.EndpointStatus(req.Status),
		MinSeverity:         openAPISeverityToDomain(req.MinSeverity),
		TimeoutSeconds:      uint32(req.TimeoutSeconds),
		RetryMaxAttempts:    uint32(req.RetryMaxAttempts),
		RetryBackoffSeconds: uint32(req.RetryBackoffSeconds),
		BearerToken:         req.BearerToken,
		ClearBearerToken:    req.ClearBearerToken,
		Secret:              req.Secret,
		ClearSecret:         req.ClearSecret,
	}, nil
}

func decodeTestRequest(r *http.Request) (webhookentity.TestInput, *middleware.HTTPError) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return webhookentity.TestInput{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "invalid_body", Message: "failed to read request body"}
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return webhookentity.TestInput{Mode: webhookentity.TestModeManual}, nil
	}

	var req testRequestDTO
	if httpErr := shared.DecodeJSON(strings.NewReader(string(body)), &req); httpErr != nil {
		return webhookentity.TestInput{}, httpErr
	}
	req.Normalize()
	if httpErr := shared.ValidateStruct(&req); httpErr != nil {
		return webhookentity.TestInput{}, httpErr
	}

	input := webhookentity.TestInput{
		Mode:     webhookentity.TestMode(req.Mode),
		Severity: openAPISeverityToDomain(req.Severity),
		Title:    req.Title,
		Message:  req.Message,
		Source:   req.Source,
	}
	return input.Normalize(), nil
}

func listEndpointsFilterFromParams(params openapi.GetV1SystemWebhooksParams) (webhookrepo.ListEndpointsFilter, *middleware.HTTPError) {
	filter := webhookrepo.ListEndpointsFilter{}
	if params.Status != nil {
		status := webhookentity.EndpointStatus(*params.Status)
		if !status.IsValid() {
			return webhookrepo.ListEndpointsFilter{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "invalid_query", Message: "status is invalid"}
		}
		filter.Status = &status
	}
	return filter, nil
}

func listDeliveriesFilterFromParams(params openapi.GetV1SystemWebhooksDeliveriesParams) (webhookrepo.ListDeliveriesFilter, *middleware.HTTPError) {
	filter := webhookrepo.ListDeliveriesFilter{
		WebhookEvent: params.WebhookEvent,
	}
	if params.EndpointId != nil {
		if *params.EndpointId <= 0 {
			return webhookrepo.ListDeliveriesFilter{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "invalid_query", Message: "endpoint_id must be > 0"}
		}
		value := uint64(*params.EndpointId)
		filter.EndpointID = &value
	}
	if params.Status != nil {
		status := webhookentity.DeliveryStatus(*params.Status)
		if !status.IsValid() {
			return webhookrepo.ListDeliveriesFilter{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "invalid_query", Message: "status is invalid"}
		}
		filter.Status = &status
	}
	if params.Limit != nil {
		if *params.Limit <= 0 {
			return webhookrepo.ListDeliveriesFilter{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "invalid_query", Message: "limit must be > 0"}
		}
		filter.Limit = uint32(*params.Limit)
	}
	if params.Offset != nil {
		if *params.Offset < 0 {
			return webhookrepo.ListDeliveriesFilter{}, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "invalid_query", Message: "offset must be >= 0"}
		}
		filter.Offset = uint32(*params.Offset)
	}
	return filter, nil
}

func openAPISeverityToDomain(value string) alertentity.Severity {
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
