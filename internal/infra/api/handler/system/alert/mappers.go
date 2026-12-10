package alert

import (
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	devicehealthevententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_event"
	evententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/event"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func toOpenAPISystemAlert(in alertentity.Alert) openapi.SystemAlert {
	out := openapi.SystemAlert{
		Acknowledged: in.Acknowledged,
		AlertType:    in.AlertType,
		CreatedAt:    in.CreatedAt,
		Id:           int64(in.ID),
		Message:      in.Message,
		Resolved:     in.Resolved,
		Severity:     openapi.SystemAlertSeverity(in.Severity),
		Source:       in.Source,
		Title:        in.Title,
		UpdatedAt:    in.UpdatedAt,
	}
	if in.ResourceType != nil {
		out.ResourceType = in.ResourceType
	}
	if in.ResourceID != nil {
		value := int64(*in.ResourceID)
		out.ResourceId = &value
	}
	if in.AcknowledgedBy != nil {
		value := int64(*in.AcknowledgedBy)
		out.AcknowledgedBy = &value
	}
	if in.AcknowledgedAt != nil {
		out.AcknowledgedAt = in.AcknowledgedAt
	}
	if in.ResolvedAt != nil {
		out.ResolvedAt = in.ResolvedAt
	}
	return out
}

func toOpenAPISystemDeviceHealthEvent(in devicehealthevententity.Event) openapi.SystemDeviceHealthEvent {
	out := openapi.SystemDeviceHealthEvent{
		Id:                int64(in.ID),
		AlertId:           int64(in.AlertID),
		AlertType:         in.AlertType,
		EventType:         openapi.SystemDeviceHealthEventType(in.EventType),
		State:             openapi.SystemAlertInventoryState(in.State),
		Severity:          openapi.SystemAlertSeverity(in.Severity),
		Title:             in.Title,
		Message:           in.Message,
		Source:            in.Source,
		ResourceType:      in.ResourceType,
		ResourceId:        int64(in.ResourceID),
		AlertAcknowledged: in.AlertAcknowledged,
		AlertResolved:     in.AlertResolved,
		OccurredAt:        in.OccurredAt,
	}
	if in.AcknowledgedBy != nil {
		value := int64(*in.AcknowledgedBy)
		out.AcknowledgedBy = &value
	}
	return out
}

func toOpenAPISystemEvent(in evententity.Event) openapi.SystemEvent {
	out := openapi.SystemEvent{
		Id:           int64(in.ID),
		AlertId:      int64(in.AlertID),
		EventType:    in.EventType,
		Severity:     openapi.SystemAlertSeverity(in.Severity),
		Title:        in.Title,
		Message:      in.Message,
		Source:       in.Source,
		State:        openapi.SystemEventState(in.State),
		Acknowledged: in.State == evententity.StateAcknowledged || in.State == evententity.StateResolved,
		Resolved:     in.State == evententity.StateResolved,
		CreatedAt:    in.CreatedAt,
		UpdatedAt:    in.UpdatedAt,
	}
	if in.ResourceType != nil {
		out.ResourceType = in.ResourceType
	}
	if in.ResourceID != nil {
		value := int64(*in.ResourceID)
		out.ResourceId = &value
	}
	if in.AcknowledgedBy != nil {
		value := int64(*in.AcknowledgedBy)
		out.AcknowledgedBy = &value
	}
	if in.AcknowledgedAt != nil {
		out.AcknowledgedAt = in.AcknowledgedAt
	}
	if in.ResolvedAt != nil {
		out.ResolvedAt = in.ResolvedAt
	}
	return out
}

func toOpenAPISystemEventAcknowledgement(in evententity.Acknowledgement) openapi.SystemEventAcknowledgement {
	out := openapi.SystemEventAcknowledgement{
		Id:             int64(in.ID),
		EventId:        int64(in.EventID),
		AlertId:        int64(in.AlertID),
		AcknowledgedAt: in.AcknowledgedAt,
		CreatedAt:      in.CreatedAt,
	}
	if in.AcknowledgedBy != nil {
		value := int64(*in.AcknowledgedBy)
		out.AcknowledgedBy = &value
	}
	if in.AcknowledgedUsername != nil {
		out.AcknowledgedUsername = in.AcknowledgedUsername
	}
	if in.AcknowledgedFullName != nil {
		out.AcknowledgedFullName = in.AcknowledgedFullName
	}
	return out
}
