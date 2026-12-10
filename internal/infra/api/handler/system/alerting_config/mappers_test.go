package alerting_config

import (
	"testing"

	alertingconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alerting_config"
)

func TestToOpenAPIConfig(t *testing.T) {
	t.Parallel()

	out := toOpenAPIConfig(alertingconfig.Config{
		SlackMaintenanceCalendarUTC: "2026-03-15",
		EmailMaintenanceCalendarUTC: "2026-03-16",
	})
	if out.SlackMaintenanceCalendarUtc != "2026-03-15" || out.EmailMaintenanceCalendarUtc != "2026-03-16" {
		t.Fatalf("out=%+v", out)
	}
}
