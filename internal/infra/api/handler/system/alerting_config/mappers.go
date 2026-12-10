package alerting_config

import (
	alertingconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alerting_config"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func toOpenAPIConfig(in alertingconfig.Config) openapi.SystemAlertMaintenanceConfig {
	return openapi.SystemAlertMaintenanceConfig{
		SlackMaintenanceCalendarUtc: in.SlackMaintenanceCalendarUTC,
		EmailMaintenanceCalendarUtc: in.EmailMaintenanceCalendarUTC,
	}
}
