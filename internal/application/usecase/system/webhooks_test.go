package system

import (
	"context"
	"testing"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	webhookentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/webhook"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	webhookrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/webhook"
)

type webhookRepoSpy struct {
	listEndpointsFn func(ctx context.Context, rctx requestcontext.RequestContext, filter webhookrepo.ListEndpointsFilter) ([]webhookentity.Endpoint, error)
	createFn        func(ctx context.Context, rctx requestcontext.RequestContext, input webhookentity.EndpointInput) (webhookentity.Endpoint, error)
	updateFn        func(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64, input webhookentity.EndpointInput) (webhookentity.Endpoint, error)
	deleteFn        func(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64) (bool, error)
	testFn          func(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64, input webhookentity.TestInput) (webhookentity.Delivery, error)
	retryFn         func(ctx context.Context, rctx requestcontext.RequestContext, deliveryID uint64) (webhookentity.Delivery, error)
}

func (s webhookRepoSpy) ListWebhookEndpoints(ctx context.Context, rctx requestcontext.RequestContext, filter webhookrepo.ListEndpointsFilter) ([]webhookentity.Endpoint, error) {
	if s.listEndpointsFn != nil {
		return s.listEndpointsFn(ctx, rctx, filter)
	}
	return nil, nil
}

func (s webhookRepoSpy) CreateWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, input webhookentity.EndpointInput) (webhookentity.Endpoint, error) {
	if s.createFn != nil {
		return s.createFn(ctx, rctx, input)
	}
	return webhookentity.Endpoint{}, nil
}

func (s webhookRepoSpy) UpdateWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64, input webhookentity.EndpointInput) (webhookentity.Endpoint, error) {
	if s.updateFn != nil {
		return s.updateFn(ctx, rctx, endpointID, input)
	}
	return webhookentity.Endpoint{}, nil
}

func (s webhookRepoSpy) DeleteWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64) (bool, error) {
	if s.deleteFn != nil {
		return s.deleteFn(ctx, rctx, endpointID)
	}
	return true, nil
}

func (s webhookRepoSpy) ListWebhookDeliveries(context.Context, requestcontext.RequestContext, webhookrepo.ListDeliveriesFilter) ([]webhookentity.Delivery, error) {
	return nil, nil
}

func (s webhookRepoSpy) TestWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64, input webhookentity.TestInput) (webhookentity.Delivery, error) {
	if s.testFn != nil {
		return s.testFn(ctx, rctx, endpointID, input)
	}
	return webhookentity.Delivery{}, nil
}

func (s webhookRepoSpy) RetryWebhookDelivery(ctx context.Context, rctx requestcontext.RequestContext, deliveryID uint64) (webhookentity.Delivery, error) {
	if s.retryFn != nil {
		return s.retryFn(ctx, rctx, deliveryID)
	}
	return webhookentity.Delivery{}, nil
}

type activityLogWriterSpy struct {
	inputs []activitylogrepo.CreateInput
}

func (s *activityLogWriterSpy) Create(ctx context.Context, rctx requestcontext.RequestContext, input activitylogrepo.CreateInput) (uint64, error) {
	s.inputs = append(s.inputs, input)
	return 1, nil
}

func (s *activityLogWriterSpy) List(context.Context, requestcontext.RequestContext, activitylogrepo.ListFilter, pagination.Pagination) ([]activitylogrepo.ActivityLog, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}

func TestWebhooks_CreateEndpoint_AuditsAction(t *testing.T) {
	logs := &activityLogWriterSpy{}
	uc := Usecase{
		Webhooks: webhookRepoSpy{
			createFn: func(_ context.Context, _ requestcontext.RequestContext, input webhookentity.EndpointInput) (webhookentity.Endpoint, error) {
				return webhookentity.Endpoint{
					ID:          5,
					Name:        input.Name,
					URL:         input.URL,
					Status:      input.Status,
					MinSeverity: input.MinSeverity,
				}, nil
			},
		},
		ActivityLogWrites: logs,
	}

	_, err := uc.CreateWebhookEndpoint(context.Background(), requestcontext.RequestContext{UserID: 7}, webhookentity.EndpointInput{
		Name:                "SecOps",
		URL:                 "https://example.com/webhook",
		Status:              webhookentity.EndpointStatusActive,
		MinSeverity:         alertentity.SeverityHigh,
		TimeoutSeconds:      5,
		RetryMaxAttempts:    1,
		RetryBackoffSeconds: 5,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(logs.inputs) != 1 {
		t.Fatalf("expected 1 audit log, got %d", len(logs.inputs))
	}
	if logs.inputs[0].Action != "system.webhook.created" {
		t.Fatalf("action=%s", logs.inputs[0].Action)
	}
}

func TestWebhooks_DeleteEndpoint_AuditsAction(t *testing.T) {
	logs := &activityLogWriterSpy{}
	uc := Usecase{
		Webhooks: webhookRepoSpy{
			listEndpointsFn: func(_ context.Context, _ requestcontext.RequestContext, _ webhookrepo.ListEndpointsFilter) ([]webhookentity.Endpoint, error) {
				return []webhookentity.Endpoint{{
					ID:          8,
					Name:        "Ops",
					URL:         "https://example.com/ops",
					Status:      webhookentity.EndpointStatusInactive,
					MinSeverity: alertentity.SeverityMedium,
				}}, nil
			},
			deleteFn: func(_ context.Context, _ requestcontext.RequestContext, endpointID uint64) (bool, error) {
				return true, nil
			},
		},
		ActivityLogWrites: logs,
	}

	deleted, err := uc.DeleteWebhookEndpoint(context.Background(), requestcontext.RequestContext{UserID: 10}, 8)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !deleted {
		t.Fatalf("expected deleted")
	}
	if len(logs.inputs) != 1 {
		t.Fatalf("expected 1 audit log, got %d", len(logs.inputs))
	}
	if logs.inputs[0].Action != "system.webhook.deleted" {
		t.Fatalf("action=%s", logs.inputs[0].Action)
	}
}

func TestWebhooks_RetryDelivery_AuditsAction(t *testing.T) {
	logs := &activityLogWriterSpy{}
	now := time.Now().UTC()
	endpointID := uint64(11)
	httpStatus := uint32(202)
	retryOf := uint64(9)
	uc := Usecase{
		Webhooks: webhookRepoSpy{
			retryFn: func(_ context.Context, _ requestcontext.RequestContext, deliveryID uint64) (webhookentity.Delivery, error) {
				return webhookentity.Delivery{
					ID:                deliveryID,
					EndpointID:        &endpointID,
					EndpointName:      "Ops",
					EndpointScope:     webhookentity.DeliveryScopeManaged,
					WebhookEvent:      "system_alert.opened",
					Status:            webhookentity.DeliveryStatusSuccess,
					HTTPStatus:        &httpStatus,
					AttemptNumber:     2,
					MaxAttempts:       3,
					RetryOfDeliveryID: &retryOf,
					AttemptedAt:       now,
					CreatedAt:         now,
				}, nil
			},
		},
		ActivityLogWrites: logs,
	}

	_, err := uc.RetryWebhookDelivery(context.Background(), requestcontext.RequestContext{UserID: 12}, 15)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(logs.inputs) != 1 {
		t.Fatalf("expected 1 audit log, got %d", len(logs.inputs))
	}
	if logs.inputs[0].Action != "system.webhook.delivery_retried" {
		t.Fatalf("action=%s", logs.inputs[0].Action)
	}
}
