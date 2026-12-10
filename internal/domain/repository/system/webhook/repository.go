package webhook

import (
	"context"
	"strings"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	webhookentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/webhook"
)

type ListEndpointsFilter struct {
	Status *webhookentity.EndpointStatus
}

type ListDeliveriesFilter struct {
	EndpointID   *uint64
	Status       *webhookentity.DeliveryStatus
	WebhookEvent *string
	Limit        uint32
	Offset       uint32
}

func (f ListDeliveriesFilter) Normalize() ListDeliveriesFilter {
	if f.WebhookEvent != nil {
		value := strings.TrimSpace(*f.WebhookEvent)
		f.WebhookEvent = &value
	}
	return f
}

type Repository interface {
	ListWebhookEndpoints(ctx context.Context, rctx requestcontext.RequestContext, filter ListEndpointsFilter) ([]webhookentity.Endpoint, error)
	CreateWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, input webhookentity.EndpointInput) (webhookentity.Endpoint, error)
	UpdateWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64, input webhookentity.EndpointInput) (webhookentity.Endpoint, error)
	DeleteWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64) (bool, error)
	ListWebhookDeliveries(ctx context.Context, rctx requestcontext.RequestContext, filter ListDeliveriesFilter) ([]webhookentity.Delivery, error)
	TestWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64, input webhookentity.TestInput) (webhookentity.Delivery, error)
	RetryWebhookDelivery(ctx context.Context, rctx requestcontext.RequestContext, deliveryID uint64) (webhookentity.Delivery, error)
}
