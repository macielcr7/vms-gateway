package system

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertingconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alerting_config"
)

const (
	alertSlackMaintenanceCalendarKey = "alerts.slack.maintenance_calendar_utc"
	alertEmailMaintenanceCalendarKey = "alerts.email.maintenance_calendar_utc"
)

func (u Usecase) GetAlertingMaintenanceConfig(ctx context.Context, rctx requestcontext.RequestContext) (alertingconfig.Config, error) {
	if u.Configs == nil {
		return alertingconfig.Config{}, interfaces.ErrUnavailable
	}

	slackValue, err := u.Configs.GetValue(ctx, rctx, alertSlackMaintenanceCalendarKey)
	if err != nil && err != interfaces.ErrNotFound {
		return alertingconfig.Config{}, err
	}

	emailValue, err := u.Configs.GetValue(ctx, rctx, alertEmailMaintenanceCalendarKey)
	if err != nil && err != interfaces.ErrNotFound {
		return alertingconfig.Config{}, err
	}

	return alertingconfig.Config{
		SlackMaintenanceCalendarUTC: slackValue,
		EmailMaintenanceCalendarUTC: emailValue,
	}, nil
}

func (u Usecase) UpdateAlertingMaintenanceConfig(ctx context.Context, rctx requestcontext.RequestContext, input alertingconfig.Config) (alertingconfig.Config, error) {
	if u.Configs == nil {
		return alertingconfig.Config{}, interfaces.ErrUnavailable
	}

	input = input.Normalize()
	if !alertingconfig.IsValidCalendarValue(input.SlackMaintenanceCalendarUTC) {
		return alertingconfig.Config{}, interfaces.ErrInvalidArgument
	}
	if !alertingconfig.IsValidCalendarValue(input.EmailMaintenanceCalendarUTC) {
		return alertingconfig.Config{}, interfaces.ErrInvalidArgument
	}

	current, err := u.GetAlertingMaintenanceConfig(ctx, rctx)
	if err != nil {
		return alertingconfig.Config{}, err
	}

	slackValue, err := u.Configs.SetValue(ctx, rctx, alertSlackMaintenanceCalendarKey, input.SlackMaintenanceCalendarUTC)
	if err != nil {
		return alertingconfig.Config{}, err
	}

	emailValue, err := u.Configs.SetValue(ctx, rctx, alertEmailMaintenanceCalendarKey, input.EmailMaintenanceCalendarUTC)
	if err != nil {
		_, _ = u.Configs.SetValue(ctx, rctx, alertSlackMaintenanceCalendarKey, current.SlackMaintenanceCalendarUTC)
		return alertingconfig.Config{}, err
	}

	return alertingconfig.Config{
		SlackMaintenanceCalendarUTC: slackValue,
		EmailMaintenanceCalendarUTC: emailValue,
	}, nil
}
