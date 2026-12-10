package alert

import (
	"context"
	"strings"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
)

type ListFilter struct {
	Resolved     *bool
	Acknowledged *bool
	Severity     *alertentity.Severity
	Source       *string
	AlertType    *string
	ResourceType *string
	ResourceID   *uint64
	Limit        uint32
	Offset       uint32
}

type UpsertInput struct {
	AlertType    string
	Severity     alertentity.Severity
	Title        string
	Message      string
	Source       string
	ResourceType *string
	ResourceID   *uint64
}

func (f ListFilter) Normalize() ListFilter {
	if f.Source != nil {
		value := strings.TrimSpace(*f.Source)
		f.Source = &value
	}
	if f.AlertType != nil {
		value := strings.TrimSpace(*f.AlertType)
		f.AlertType = &value
	}
	if f.ResourceType != nil {
		value := strings.TrimSpace(*f.ResourceType)
		f.ResourceType = &value
	}
	return f
}

type Repository interface {
	UpsertAlert(ctx context.Context, rctx requestcontext.RequestContext, input UpsertInput) (alertentity.Alert, bool, error)
	ListAlerts(ctx context.Context, rctx requestcontext.RequestContext, filter ListFilter) ([]alertentity.Alert, error)
	AcknowledgeAlert(ctx context.Context, rctx requestcontext.RequestContext, alertID uint64, acknowledgedBy *uint64) (alertentity.Alert, bool, error)
	ResolveAlert(ctx context.Context, rctx requestcontext.RequestContext, alertID uint64) (alertentity.Alert, bool, error)
}
