package system

import (
	"context"
	"encoding/json"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	webhookentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/webhook"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	webhookrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/webhook"
)

func (u Usecase) ListWebhookEndpoints(ctx context.Context, rctx requestcontext.RequestContext, filter webhookrepo.ListEndpointsFilter) ([]webhookentity.Endpoint, error) {
	if u.Webhooks == nil {
		return nil, interfaces.ErrUnavailable
	}
	if filter.Status != nil && !filter.Status.IsValid() {
		return nil, interfaces.ErrInvalidArgument
	}
	return u.Webhooks.ListWebhookEndpoints(ctx, rctx, filter)
}

func (u Usecase) CreateWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, input webhookentity.EndpointInput) (webhookentity.Endpoint, error) {
	if u.Webhooks == nil {
		return webhookentity.Endpoint{}, interfaces.ErrUnavailable
	}
	input = input.Normalize()
	if !input.IsValid() {
		return webhookentity.Endpoint{}, interfaces.ErrInvalidArgument
	}
	item, err := u.Webhooks.CreateWebhookEndpoint(ctx, rctx, input)
	if err != nil {
		return webhookentity.Endpoint{}, err
	}
	u.recordWebhookEndpointAudit(ctx, rctx, "system.webhook.created", item)
	return item, nil
}

func (u Usecase) UpdateWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64, input webhookentity.EndpointInput) (webhookentity.Endpoint, error) {
	if u.Webhooks == nil {
		return webhookentity.Endpoint{}, interfaces.ErrUnavailable
	}
	if endpointID == 0 {
		return webhookentity.Endpoint{}, interfaces.ErrInvalidArgument
	}
	input = input.Normalize()
	if !input.IsValid() {
		return webhookentity.Endpoint{}, interfaces.ErrInvalidArgument
	}
	item, err := u.Webhooks.UpdateWebhookEndpoint(ctx, rctx, endpointID, input)
	if err != nil {
		return webhookentity.Endpoint{}, err
	}
	u.recordWebhookEndpointAudit(ctx, rctx, "system.webhook.updated", item)
	return item, nil
}

func (u Usecase) DeleteWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64) (bool, error) {
	if u.Webhooks == nil {
		return false, interfaces.ErrUnavailable
	}
	if endpointID == 0 {
		return false, interfaces.ErrInvalidArgument
	}
	existing := u.findWebhookEndpointForAudit(ctx, rctx, endpointID)
	deleted, err := u.Webhooks.DeleteWebhookEndpoint(ctx, rctx, endpointID)
	if err != nil {
		return false, err
	}
	if deleted && existing != nil {
		u.recordWebhookEndpointAudit(ctx, rctx, "system.webhook.deleted", *existing)
	}
	return deleted, nil
}

func (u Usecase) ListWebhookDeliveries(ctx context.Context, rctx requestcontext.RequestContext, filter webhookrepo.ListDeliveriesFilter) ([]webhookentity.Delivery, error) {
	if u.Webhooks == nil {
		return nil, interfaces.ErrUnavailable
	}
	filter = filter.Normalize()
	if filter.EndpointID != nil && *filter.EndpointID == 0 {
		return nil, interfaces.ErrInvalidArgument
	}
	if filter.Status != nil && !filter.Status.IsValid() {
		return nil, interfaces.ErrInvalidArgument
	}
	if filter.WebhookEvent != nil && *filter.WebhookEvent == "" {
		return nil, interfaces.ErrInvalidArgument
	}
	switch {
	case filter.Limit == 0:
		filter.Limit = defaultListLimit
	case filter.Limit > maxListLimit:
		return nil, interfaces.ErrInvalidArgument
	}
	return u.Webhooks.ListWebhookDeliveries(ctx, rctx, filter)
}

func (u Usecase) TestWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64, input webhookentity.TestInput) (webhookentity.Delivery, error) {
	if u.Webhooks == nil {
		return webhookentity.Delivery{}, interfaces.ErrUnavailable
	}
	if endpointID == 0 {
		return webhookentity.Delivery{}, interfaces.ErrInvalidArgument
	}
	input = input.Normalize()
	if !input.IsValid() {
		return webhookentity.Delivery{}, interfaces.ErrInvalidArgument
	}
	item, err := u.Webhooks.TestWebhookEndpoint(ctx, rctx, endpointID, input)
	if err != nil {
		return webhookentity.Delivery{}, err
	}
	u.recordWebhookDeliveryAudit(ctx, rctx, "system.webhook.tested", item)
	return item, nil
}

func (u Usecase) RetryWebhookDelivery(ctx context.Context, rctx requestcontext.RequestContext, deliveryID uint64) (webhookentity.Delivery, error) {
	if u.Webhooks == nil {
		return webhookentity.Delivery{}, interfaces.ErrUnavailable
	}
	if deliveryID == 0 {
		return webhookentity.Delivery{}, interfaces.ErrInvalidArgument
	}
	item, err := u.Webhooks.RetryWebhookDelivery(ctx, rctx, deliveryID)
	if err != nil {
		return webhookentity.Delivery{}, err
	}
	u.recordWebhookDeliveryAudit(ctx, rctx, "system.webhook.delivery_retried", item)
	return item, nil
}

func (u Usecase) findWebhookEndpointForAudit(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64) *webhookentity.Endpoint {
	items, err := u.Webhooks.ListWebhookEndpoints(ctx, rctx, webhookrepo.ListEndpointsFilter{})
	if err != nil {
		return nil
	}
	for _, item := range items {
		if item.ID == endpointID {
			endpoint := item
			return &endpoint
		}
	}
	return nil
}

func (u Usecase) recordWebhookEndpointAudit(ctx context.Context, rctx requestcontext.RequestContext, action string, item webhookentity.Endpoint) {
	if u.ActivityLogWrites == nil {
		return
	}
	_, _ = u.ActivityLogWrites.Create(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       rctx.UserID,
		Action:       action,
		ResourceType: "webhook_endpoint",
		ResourceID:   item.ID,
		DetailsJSON:  mustMarshalSystemAuditDetails(map[string]any{"endpoint_id": item.ID, "name": item.Name, "url": item.URL, "status": item.Status, "min_severity": item.MinSeverity}),
		IPAddress:    rctx.IP,
		UserAgent:    rctx.UserAgent,
	})
}

func (u Usecase) recordWebhookDeliveryAudit(ctx context.Context, rctx requestcontext.RequestContext, action string, item webhookentity.Delivery) {
	if u.ActivityLogWrites == nil {
		return
	}
	_, _ = u.ActivityLogWrites.Create(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       rctx.UserID,
		Action:       action,
		ResourceType: "webhook_delivery",
		ResourceID:   item.ID,
		DetailsJSON: mustMarshalSystemAuditDetails(map[string]any{
			"delivery_id":    item.ID,
			"endpoint_id":    item.EndpointID,
			"endpoint_name":  item.EndpointName,
			"webhook_event":  item.WebhookEvent,
			"status":         item.Status,
			"attempt_number": item.AttemptNumber,
			"max_attempts":   item.MaxAttempts,
			"http_status":    item.HTTPStatus,
			"retry_of_id":    item.RetryOfDeliveryID,
			"endpoint_scope": item.EndpointScope,
		}),
		IPAddress: rctx.IP,
		UserAgent: rctx.UserAgent,
	})
}

func mustMarshalSystemAuditDetails(v map[string]any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(raw)
}
