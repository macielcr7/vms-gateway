package webhook

import (
	webhookentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/webhook"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func toOpenAPIEndpoint(in webhookentity.Endpoint) openapi.SystemWebhookEndpoint {
	out := openapi.SystemWebhookEndpoint{
		Id:                      int64(in.ID),
		Name:                    in.Name,
		Url:                     in.URL,
		Status:                  openapi.SystemWebhookEndpointStatus(in.Status),
		MinSeverity:             openapi.SystemAlertSeverity(in.MinSeverity),
		TimeoutSeconds:          int(in.TimeoutSeconds),
		RetryMaxAttempts:        int(in.RetryMaxAttempts),
		RetryBackoffSeconds:     int(in.RetryBackoffSeconds),
		HasBearerToken:          in.HasBearerToken,
		HasSecret:               in.HasSecret,
		LastDeliveryAttemptedAt: in.LastDeliveryAttemptedAt,
		SuccessCount24h:         int(in.SuccessCount24h),
		FailedCount24h:          int(in.FailedCount24h),
		CreatedAt:               in.CreatedAt,
		UpdatedAt:               in.UpdatedAt,
	}
	if in.Description != nil {
		out.Description = in.Description
	}
	if in.LastDeliveryStatus != nil {
		value := openapi.SystemWebhookDeliveryStatus(*in.LastDeliveryStatus)
		out.LastDeliveryStatus = &value
	}
	if in.LastErrorMessage != nil {
		out.LastErrorMessage = in.LastErrorMessage
	}
	return out
}

func toOpenAPIDelivery(in webhookentity.Delivery) openapi.SystemWebhookDelivery {
	out := openapi.SystemWebhookDelivery{
		Id:                  int64(in.ID),
		EndpointName:        in.EndpointName,
		EndpointUrl:         in.EndpointURL,
		EndpointScope:       openapi.SystemWebhookDeliveryScope(in.EndpointScope),
		AlertId:             int64(in.AlertID),
		WebhookEvent:        in.WebhookEvent,
		Status:              openapi.SystemWebhookDeliveryStatus(in.Status),
		DurationMs:          int(in.DurationMs),
		AttemptNumber:       int(in.AttemptNumber),
		MaxAttempts:         int(in.MaxAttempts),
		RetryBackoffSeconds: int(in.RetryBackoffSeconds),
		AttemptedAt:         in.AttemptedAt,
		CreatedAt:           in.CreatedAt,
	}
	if in.EndpointID != nil {
		value := int64(*in.EndpointID)
		out.EndpointId = &value
	}
	if in.HTTPStatus != nil {
		value := int(*in.HTTPStatus)
		out.HttpStatus = &value
	}
	if in.ErrorMessage != nil {
		out.ErrorMessage = in.ErrorMessage
	}
	if in.RetryOfDeliveryID != nil {
		value := int64(*in.RetryOfDeliveryID)
		out.RetryOfDeliveryId = &value
	}
	if in.NextAttemptAt != nil {
		out.NextAttemptAt = in.NextAttemptAt
	}
	return out
}

func toOpenAPIDeliveryResponse(in webhookentity.Delivery) openapi.SystemWebhookDeliveryResponse {
	return openapi.SystemWebhookDeliveryResponse{Data: toOpenAPIDelivery(in)}
}
