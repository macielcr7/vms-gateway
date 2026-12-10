package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	externalevententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/external_event"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) RecordExternalEvent(ctx context.Context, rctx requestcontext.RequestContext, input externalevententity.RecordInput) (externalevententity.ExternalEvent, error) {
	resp, err := r.client.System.RecordSystemExternalEvent(ctx, &systempb.RecordSystemExternalEventRequest{
		Context:        grpcdbshared.ToCommonRequestContext(rctx),
		AlertId:        input.AlertID,
		EventType:      input.EventType,
		Severity:       severityToProto(input.Severity),
		Title:          input.Title,
		Message:        input.Message,
		Source:         input.Source,
		ResourceType:   input.ResourceType,
		ResourceId:     input.ResourceID,
		Deduplicated:   input.Deduplicated,
		RawPayloadJson: input.RawPayloadJSON,
	})
	if err != nil {
		return externalevententity.ExternalEvent{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetEvent() == nil {
		return externalevententity.ExternalEvent{}, fmt.Errorf("missing external event in response")
	}
	return mapExternalEvent(resp.GetEvent()), nil
}

func mapExternalEvent(in *systempb.SystemExternalEvent) externalevententity.ExternalEvent {
	if in == nil {
		return externalevententity.ExternalEvent{}
	}
	return externalevententity.ExternalEvent{
		ID:             in.GetId(),
		AlertID:        in.GetAlertId(),
		EventType:      in.GetEventType(),
		Severity:       severityFromProto(in.GetSeverity()),
		Title:          in.GetTitle(),
		Message:        in.GetMessage(),
		Source:         in.GetSource(),
		ResourceType:   in.ResourceType,
		ResourceID:     in.ResourceId,
		Deduplicated:   in.GetDeduplicated(),
		CorrelationID:  in.CorrelationId,
		RequestID:      in.RequestId,
		IdempotencyKey: in.IdempotencyKey,
		SourceService:  in.SourceService,
		RawPayloadJSON: in.GetRawPayloadJson(),
		CreatedAt:      grpcdbshared.TsToTime(in.GetCreatedAt()),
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
