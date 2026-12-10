package grpcdb

import (
	"context"
	"fmt"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	webhookentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/webhook"
	webhookrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/webhook"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) ListWebhookEndpoints(ctx context.Context, rctx requestcontext.RequestContext, filter webhookrepo.ListEndpointsFilter) ([]webhookentity.Endpoint, error) {
	resp, err := r.client.System.ListSystemWebhookEndpoints(ctx, &systempb.ListSystemWebhookEndpointsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Status:  endpointStatusPtrToProto(filter.Status),
	})
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}
	out := make([]webhookentity.Endpoint, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		if item == nil {
			continue
		}
		out = append(out, toDomainEndpoint(item))
	}
	return out, nil
}

func (r *Repository) CreateWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, input webhookentity.EndpointInput) (webhookentity.Endpoint, error) {
	resp, err := r.client.System.CreateSystemWebhookEndpoint(ctx, &systempb.CreateSystemWebhookEndpointRequest{
		Context:             grpcdbshared.ToCommonRequestContext(rctx),
		Name:                input.Name,
		Description:         input.Description,
		Url:                 input.URL,
		Status:              endpointStatusToProto(input.Status),
		MinSeverity:         severityToProto(input.MinSeverity),
		TimeoutSeconds:      input.TimeoutSeconds,
		RetryMaxAttempts:    input.RetryMaxAttempts,
		RetryBackoffSeconds: input.RetryBackoffSeconds,
		BearerToken:         input.BearerToken,
		Secret:              input.Secret,
	})
	if err != nil {
		return webhookentity.Endpoint{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetEndpoint() == nil {
		return webhookentity.Endpoint{}, fmt.Errorf("missing endpoint in response")
	}
	return toDomainEndpoint(resp.GetEndpoint()), nil
}

func (r *Repository) UpdateWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64, input webhookentity.EndpointInput) (webhookentity.Endpoint, error) {
	resp, err := r.client.System.UpdateSystemWebhookEndpoint(ctx, &systempb.UpdateSystemWebhookEndpointRequest{
		Context:             grpcdbshared.ToCommonRequestContext(rctx),
		EndpointId:          endpointID,
		Name:                input.Name,
		Description:         input.Description,
		Url:                 input.URL,
		Status:              endpointStatusToProto(input.Status),
		MinSeverity:         severityToProto(input.MinSeverity),
		TimeoutSeconds:      input.TimeoutSeconds,
		RetryMaxAttempts:    input.RetryMaxAttempts,
		RetryBackoffSeconds: input.RetryBackoffSeconds,
		BearerToken:         input.BearerToken,
		ClearBearerToken:    input.ClearBearerToken,
		Secret:              input.Secret,
		ClearSecret:         input.ClearSecret,
	})
	if err != nil {
		return webhookentity.Endpoint{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetEndpoint() == nil {
		return webhookentity.Endpoint{}, fmt.Errorf("missing endpoint in response")
	}
	return toDomainEndpoint(resp.GetEndpoint()), nil
}

func (r *Repository) DeleteWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64) (bool, error) {
	resp, err := r.client.System.DeleteSystemWebhookEndpoint(ctx, &systempb.DeleteSystemWebhookEndpointRequest{
		Context:    grpcdbshared.ToCommonRequestContext(rctx),
		EndpointId: endpointID,
	})
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetDeleted(), nil
}

func (r *Repository) ListWebhookDeliveries(ctx context.Context, rctx requestcontext.RequestContext, filter webhookrepo.ListDeliveriesFilter) ([]webhookentity.Delivery, error) {
	resp, err := r.client.System.ListSystemWebhookDeliveries(ctx, &systempb.ListSystemWebhookDeliveriesRequest{
		Context:      grpcdbshared.ToCommonRequestContext(rctx),
		EndpointId:   filter.EndpointID,
		Status:       deliveryStatusPtrToProto(filter.Status),
		WebhookEvent: filter.WebhookEvent,
		Limit:        filter.Limit,
		Offset:       filter.Offset,
	})
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}
	out := make([]webhookentity.Delivery, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		if item == nil {
			continue
		}
		out = append(out, toDomainDelivery(item))
	}
	return out, nil
}

func (r *Repository) TestWebhookEndpoint(ctx context.Context, rctx requestcontext.RequestContext, endpointID uint64, input webhookentity.TestInput) (webhookentity.Delivery, error) {
	resp, err := r.client.System.TestSystemWebhookEndpoint(ctx, &systempb.TestSystemWebhookEndpointRequest{
		Context:    grpcdbshared.ToCommonRequestContext(rctx),
		EndpointId: endpointID,
		Mode:       testModeToProto(input.Mode),
		Severity:   severityToProto(input.Severity),
		Title:      input.Title,
		Message:    input.Message,
		Source:     input.Source,
	})
	if err != nil {
		return webhookentity.Delivery{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetDelivery() == nil {
		return webhookentity.Delivery{}, fmt.Errorf("missing delivery in response")
	}
	return toDomainDelivery(resp.GetDelivery()), nil
}

func testModeToProto(value webhookentity.TestMode) systempb.SystemWebhookTestMode {
	switch value {
	case webhookentity.TestModeManual:
		return systempb.SystemWebhookTestMode_SYSTEM_WEBHOOK_TEST_MODE_MANUAL
	case webhookentity.TestModeAlertOpened:
		return systempb.SystemWebhookTestMode_SYSTEM_WEBHOOK_TEST_MODE_ALERT_OPENED
	default:
		return systempb.SystemWebhookTestMode_SYSTEM_WEBHOOK_TEST_MODE_UNSPECIFIED
	}
}

func (r *Repository) RetryWebhookDelivery(ctx context.Context, rctx requestcontext.RequestContext, deliveryID uint64) (webhookentity.Delivery, error) {
	resp, err := r.client.System.RetrySystemWebhookDelivery(ctx, &systempb.RetrySystemWebhookDeliveryRequest{
		Context:    grpcdbshared.ToCommonRequestContext(rctx),
		DeliveryId: deliveryID,
	})
	if err != nil {
		return webhookentity.Delivery{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetDelivery() == nil {
		return webhookentity.Delivery{}, fmt.Errorf("missing delivery in response")
	}
	return toDomainDelivery(resp.GetDelivery()), nil
}

func toDomainEndpoint(in *systempb.SystemWebhookEndpoint) webhookentity.Endpoint {
	if in == nil {
		return webhookentity.Endpoint{}
	}
	return webhookentity.Endpoint{
		ID:                      in.GetId(),
		Name:                    in.GetName(),
		Description:             in.Description,
		URL:                     in.GetUrl(),
		Status:                  endpointStatusFromProto(in.GetStatus()),
		MinSeverity:             severityFromProto(in.GetMinSeverity()),
		TimeoutSeconds:          in.GetTimeoutSeconds(),
		RetryMaxAttempts:        in.GetRetryMaxAttempts(),
		RetryBackoffSeconds:     in.GetRetryBackoffSeconds(),
		HasBearerToken:          in.GetHasBearerToken(),
		HasSecret:               in.GetHasSecret(),
		LastDeliveryStatus:      deliveryStatusOptionalFromProto(in.LastDeliveryStatus),
		LastDeliveryAttemptedAt: tsPtrToTime(in.GetLastDeliveryAttemptedAt()),
		LastErrorMessage:        in.LastErrorMessage,
		SuccessCount24h:         in.GetSuccessCount_24H(),
		FailedCount24h:          in.GetFailedCount_24H(),
		CreatedAt:               grpcdbshared.TsToTime(in.GetCreatedAt()),
		UpdatedAt:               grpcdbshared.TsToTime(in.GetUpdatedAt()),
	}
}

func deliveryStatusOptionalFromProto(value *systempb.SystemWebhookDeliveryStatus) *webhookentity.DeliveryStatus {
	if value == nil {
		return nil
	}
	out := deliveryStatusFromProto(*value)
	return &out
}

func tsPtrToTime(value *timestamppb.Timestamp) *time.Time {
	if value == nil {
		return nil
	}
	out := grpcdbshared.TsToTime(value)
	return &out
}

func toDomainDelivery(in *systempb.SystemWebhookDelivery) webhookentity.Delivery {
	if in == nil {
		return webhookentity.Delivery{}
	}
	return webhookentity.Delivery{
		ID:                  in.GetId(),
		EndpointID:          in.EndpointId,
		EndpointName:        in.GetEndpointName(),
		EndpointURL:         in.GetEndpointUrl(),
		EndpointScope:       deliveryScopeFromProto(in.GetEndpointScope()),
		AlertID:             in.GetAlertId(),
		WebhookEvent:        in.GetWebhookEvent(),
		Status:              deliveryStatusFromProto(in.GetStatus()),
		HTTPStatus:          in.HttpStatus,
		DurationMs:          in.GetDurationMs(),
		ErrorMessage:        in.ErrorMessage,
		RetryOfDeliveryID:   in.RetryOfDeliveryId,
		AttemptNumber:       in.GetAttemptNumber(),
		MaxAttempts:         in.GetMaxAttempts(),
		RetryBackoffSeconds: in.GetRetryBackoffSeconds(),
		NextAttemptAt:       tsPtrToTime(in.GetNextAttemptAt()),
		AttemptedAt:         grpcdbshared.TsToTime(in.GetAttemptedAt()),
		CreatedAt:           grpcdbshared.TsToTime(in.GetCreatedAt()),
	}
}

func endpointStatusFromProto(value systempb.SystemWebhookEndpointStatus) webhookentity.EndpointStatus {
	switch value {
	case systempb.SystemWebhookEndpointStatus_SYSTEM_WEBHOOK_ENDPOINT_STATUS_ACTIVE:
		return webhookentity.EndpointStatusActive
	case systempb.SystemWebhookEndpointStatus_SYSTEM_WEBHOOK_ENDPOINT_STATUS_INACTIVE:
		return webhookentity.EndpointStatusInactive
	default:
		return ""
	}
}

func endpointStatusToProto(value webhookentity.EndpointStatus) systempb.SystemWebhookEndpointStatus {
	switch value {
	case webhookentity.EndpointStatusActive:
		return systempb.SystemWebhookEndpointStatus_SYSTEM_WEBHOOK_ENDPOINT_STATUS_ACTIVE
	case webhookentity.EndpointStatusInactive:
		return systempb.SystemWebhookEndpointStatus_SYSTEM_WEBHOOK_ENDPOINT_STATUS_INACTIVE
	default:
		return systempb.SystemWebhookEndpointStatus_SYSTEM_WEBHOOK_ENDPOINT_STATUS_UNSPECIFIED
	}
}

func endpointStatusPtrToProto(value *webhookentity.EndpointStatus) *systempb.SystemWebhookEndpointStatus {
	if value == nil {
		return nil
	}
	out := endpointStatusToProto(*value)
	return &out
}

func deliveryScopeFromProto(value systempb.SystemWebhookDeliveryScope) webhookentity.DeliveryScope {
	switch value {
	case systempb.SystemWebhookDeliveryScope_SYSTEM_WEBHOOK_DELIVERY_SCOPE_MANAGED:
		return webhookentity.DeliveryScopeManaged
	case systempb.SystemWebhookDeliveryScope_SYSTEM_WEBHOOK_DELIVERY_SCOPE_ENVIRONMENT:
		return webhookentity.DeliveryScopeEnvironment
	default:
		return ""
	}
}

func deliveryStatusFromProto(value systempb.SystemWebhookDeliveryStatus) webhookentity.DeliveryStatus {
	switch value {
	case systempb.SystemWebhookDeliveryStatus_SYSTEM_WEBHOOK_DELIVERY_STATUS_SUCCESS:
		return webhookentity.DeliveryStatusSuccess
	case systempb.SystemWebhookDeliveryStatus_SYSTEM_WEBHOOK_DELIVERY_STATUS_FAILED:
		return webhookentity.DeliveryStatusFailed
	default:
		return ""
	}
}

func deliveryStatusToProto(value webhookentity.DeliveryStatus) systempb.SystemWebhookDeliveryStatus {
	switch value {
	case webhookentity.DeliveryStatusSuccess:
		return systempb.SystemWebhookDeliveryStatus_SYSTEM_WEBHOOK_DELIVERY_STATUS_SUCCESS
	case webhookentity.DeliveryStatusFailed:
		return systempb.SystemWebhookDeliveryStatus_SYSTEM_WEBHOOK_DELIVERY_STATUS_FAILED
	default:
		return systempb.SystemWebhookDeliveryStatus_SYSTEM_WEBHOOK_DELIVERY_STATUS_UNSPECIFIED
	}
}

func deliveryStatusPtrToProto(value *webhookentity.DeliveryStatus) *systempb.SystemWebhookDeliveryStatus {
	if value == nil {
		return nil
	}
	out := deliveryStatusToProto(*value)
	return &out
}

func severityFromProto(value systempb.SystemAlertSeverity) alertentity.Severity {
	switch value {
	case systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_LOW:
		return alertentity.SeverityLow
	case systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_MEDIUM:
		return alertentity.SeverityMedium
	case systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_HIGH:
		return alertentity.SeverityHigh
	case systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_CRITICAL:
		return alertentity.SeverityCritical
	default:
		return ""
	}
}

func severityToProto(value alertentity.Severity) systempb.SystemAlertSeverity {
	switch value {
	case alertentity.SeverityLow:
		return systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_LOW
	case alertentity.SeverityMedium:
		return systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_MEDIUM
	case alertentity.SeverityHigh:
		return systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_HIGH
	case alertentity.SeverityCritical:
		return systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_CRITICAL
	default:
		return systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_UNSPECIFIED
	}
}
