package system

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
)

const (
	defaultListLimit = uint32(100)
	maxListLimit     = uint32(500)
)

func (u Usecase) ListAlerts(ctx context.Context, rctx requestcontext.RequestContext, filter alertrepo.ListFilter) ([]alertentity.Alert, error) {
	if u.Alerts == nil {
		return nil, interfaces.ErrUnavailable
	}

	filter = filter.Normalize()
	if filter.Severity != nil && !filter.Severity.IsValid() {
		return nil, interfaces.ErrInvalidArgument
	}
	if filter.Source != nil && *filter.Source == "" {
		return nil, interfaces.ErrInvalidArgument
	}
	if filter.AlertType != nil && *filter.AlertType == "" {
		return nil, interfaces.ErrInvalidArgument
	}
	if (filter.ResourceType == nil) != (filter.ResourceID == nil) {
		return nil, interfaces.ErrInvalidArgument
	}
	if filter.ResourceType != nil && *filter.ResourceType == "" {
		return nil, interfaces.ErrInvalidArgument
	}
	switch {
	case filter.Limit == 0:
		filter.Limit = defaultListLimit
	case filter.Limit > maxListLimit:
		return nil, interfaces.ErrInvalidArgument
	}

	return u.Alerts.ListAlerts(ctx, rctx, filter)
}

func (u Usecase) AcknowledgeAlert(ctx context.Context, rctx requestcontext.RequestContext, alertID uint64) (alertentity.Alert, bool, error) {
	if u.Alerts == nil {
		return alertentity.Alert{}, false, interfaces.ErrUnavailable
	}
	if alertID == 0 {
		return alertentity.Alert{}, false, interfaces.ErrInvalidArgument
	}

	var acknowledgedBy *uint64
	if rctx.UserID != 0 {
		acknowledgedBy = &rctx.UserID
	}

	return u.Alerts.AcknowledgeAlert(ctx, rctx, alertID, acknowledgedBy)
}

func (u Usecase) ResolveAlert(ctx context.Context, rctx requestcontext.RequestContext, alertID uint64) (alertentity.Alert, bool, error) {
	if u.Alerts == nil {
		return alertentity.Alert{}, false, interfaces.ErrUnavailable
	}
	if alertID == 0 {
		return alertentity.Alert{}, false, interfaces.ErrInvalidArgument
	}

	return u.Alerts.ResolveAlert(ctx, rctx, alertID)
}
