package system

import (
	"context"
	"strings"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
)

type UpsertAlertInput = alertrepo.UpsertInput

func (u Usecase) UpsertAlert(ctx context.Context, rctx requestcontext.RequestContext, input UpsertAlertInput) (alertentity.Alert, bool, error) {
	if u.Alerts == nil {
		return alertentity.Alert{}, false, interfaces.ErrUnavailable
	}

	input.AlertType = strings.TrimSpace(input.AlertType)
	input.Title = strings.TrimSpace(input.Title)
	input.Message = strings.TrimSpace(input.Message)
	input.Source = strings.TrimSpace(input.Source)
	if input.ResourceType != nil {
		value := strings.TrimSpace(*input.ResourceType)
		input.ResourceType = &value
	}

	if input.AlertType == "" || input.Title == "" || input.Message == "" || input.Source == "" {
		return alertentity.Alert{}, false, interfaces.ErrInvalidArgument
	}
	if !input.Severity.IsValid() {
		return alertentity.Alert{}, false, interfaces.ErrInvalidArgument
	}
	if (input.ResourceType == nil) != (input.ResourceID == nil) {
		return alertentity.Alert{}, false, interfaces.ErrInvalidArgument
	}
	if input.ResourceType != nil && *input.ResourceType == "" {
		return alertentity.Alert{}, false, interfaces.ErrInvalidArgument
	}
	if input.ResourceID != nil && *input.ResourceID == 0 {
		return alertentity.Alert{}, false, interfaces.ErrInvalidArgument
	}

	return u.Alerts.UpsertAlert(ctx, rctx, input)
}
