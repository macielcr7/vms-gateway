package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) UpsertAlert(ctx context.Context, rctx requestcontext.RequestContext, input alertrepo.UpsertInput) (alertentity.Alert, bool, error) {
	resp, err := r.client.System.UpsertSystemAlert(ctx, &systempb.UpsertSystemAlertRequest{
		Context:      grpcdbshared.ToCommonRequestContext(rctx),
		AlertType:    input.AlertType,
		Severity:     severityToProto(input.Severity),
		Title:        input.Title,
		Message:      input.Message,
		Source:       input.Source,
		ResourceType: input.ResourceType,
		ResourceId:   input.ResourceID,
	})
	if err != nil {
		return alertentity.Alert{}, false, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetAlert() == nil {
		return alertentity.Alert{}, false, fmt.Errorf("missing alert in response")
	}
	return ToDomainAlert(resp.GetAlert()), resp.GetDeduplicated(), nil
}

func (r *Repository) ListAlerts(ctx context.Context, rctx requestcontext.RequestContext, filter alertrepo.ListFilter) ([]alertentity.Alert, error) {
	resp, err := r.client.System.ListSystemAlerts(ctx, &systempb.ListSystemAlertsRequest{
		Context:      grpcdbshared.ToCommonRequestContext(rctx),
		Resolved:     filter.Resolved,
		Acknowledged: filter.Acknowledged,
		Severity:     severityPtrToProto(filter.Severity),
		Source:       filter.Source,
		AlertType:    filter.AlertType,
		ResourceType: filter.ResourceType,
		ResourceId:   filter.ResourceID,
		Limit:        filter.Limit,
		Offset:       filter.Offset,
	})
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}

	out := make([]alertentity.Alert, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		if item == nil {
			continue
		}
		out = append(out, ToDomainAlert(item))
	}
	return out, nil
}

func (r *Repository) CountAlerts(ctx context.Context, rctx requestcontext.RequestContext, filter alertrepo.ListFilter) (uint64, error) {
	resp, err := r.client.System.CountSystemAlerts(ctx, &systempb.CountSystemAlertsRequest{
		Context:      grpcdbshared.ToCommonRequestContext(rctx),
		Resolved:     filter.Resolved,
		Acknowledged: filter.Acknowledged,
		Severity:     severityPtrToProto(filter.Severity),
		Source:       filter.Source,
		AlertType:    filter.AlertType,
		ResourceType: filter.ResourceType,
		ResourceId:   filter.ResourceID,
	})
	if err != nil {
		return 0, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetTotal(), nil
}

func (r *Repository) AcknowledgeAlert(ctx context.Context, rctx requestcontext.RequestContext, alertID uint64, acknowledgedBy *uint64) (alertentity.Alert, bool, error) {
	resp, err := r.client.System.AcknowledgeSystemAlert(ctx, &systempb.AcknowledgeSystemAlertRequest{
		Context:        grpcdbshared.ToCommonRequestContext(rctx),
		AlertId:        alertID,
		AcknowledgedBy: acknowledgedBy,
	})
	if err != nil {
		return alertentity.Alert{}, false, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetAlert() == nil {
		return alertentity.Alert{}, false, fmt.Errorf("missing alert in response")
	}
	return ToDomainAlert(resp.GetAlert()), resp.GetUpdated(), nil
}

func (r *Repository) ResolveAlert(ctx context.Context, rctx requestcontext.RequestContext, alertID uint64) (alertentity.Alert, bool, error) {
	resp, err := r.client.System.ResolveSystemAlert(ctx, &systempb.ResolveSystemAlertRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		AlertId: alertID,
	})
	if err != nil {
		return alertentity.Alert{}, false, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetAlert() == nil {
		return alertentity.Alert{}, false, fmt.Errorf("missing alert in response")
	}
	return ToDomainAlert(resp.GetAlert()), resp.GetUpdated(), nil
}

// ToDomainAlert maps alerts from both the alert list and the fleet inventory.
func ToDomainAlert(in *systempb.SystemAlert) alertentity.Alert {
	if in == nil {
		return alertentity.Alert{}
	}
	return alertentity.Alert{
		ID:             in.GetId(),
		AlertType:      in.GetAlertType(),
		Severity:       severityFromProto(in.GetSeverity()),
		Title:          in.GetTitle(),
		Message:        in.GetMessage(),
		Source:         in.GetSource(),
		ResourceType:   in.ResourceType,
		ResourceID:     in.ResourceId,
		Acknowledged:   in.GetAcknowledged(),
		AcknowledgedBy: in.AcknowledgedBy,
		AcknowledgedAt: tsPtr(in.GetAcknowledgedAt()),
		Resolved:       in.GetResolved(),
		ResolvedAt:     tsPtr(in.GetResolvedAt()),
		CreatedAt:      grpcdbshared.TsToTime(in.GetCreatedAt()),
		UpdatedAt:      grpcdbshared.TsToTime(in.GetUpdatedAt()),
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

func severityPtrToProto(value *alertentity.Severity) *systempb.SystemAlertSeverity {
	if value == nil {
		return nil
	}

	out := severityToProto(*value)
	return &out
}
