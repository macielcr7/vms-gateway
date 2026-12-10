package alerting_config

import (
	"net/http"

	"github.com/gin-gonic/gin"

	alertingconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alerting_config"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

type updateRequestDTO struct {
	SlackMaintenanceCalendarUTC string `json:"slack_maintenance_calendar_utc" valid:"optional,stringlength(0|4096)"`
	EmailMaintenanceCalendarUTC string `json:"email_maintenance_calendar_utc" valid:"optional,stringlength(0|4096)"`
}

func (r *updateRequestDTO) Normalize() {
	cfg := alertingconfig.Config{
		SlackMaintenanceCalendarUTC: r.SlackMaintenanceCalendarUTC,
		EmailMaintenanceCalendarUTC: r.EmailMaintenanceCalendarUTC,
	}.Normalize()
	r.SlackMaintenanceCalendarUTC = cfg.SlackMaintenanceCalendarUTC
	r.EmailMaintenanceCalendarUTC = cfg.EmailMaintenanceCalendarUTC
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (h Handler) GetV1SystemAlertingMaintenanceConfig(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.alerting.maintenance.get", "alerting_config.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		cfg, err := h.ctx.Deps.SystemUC.GetAlertingMaintenanceConfig(r.Context(), middleware.RequestContext(r))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.SystemAlertMaintenanceConfigResponse{
			Data: toOpenAPIConfig(cfg),
		}, nil
	})
}

func (h Handler) PutV1SystemAlertingMaintenanceConfig(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.alerting.maintenance.update", "alerting_config.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.alerting.maintenance.update", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req updateRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := shared.ValidateStruct(&req); httpErr != nil {
				return 0, nil, httpErr
			}

			cfg, err := h.ctx.Deps.SystemUC.UpdateAlertingMaintenanceConfig(r.Context(), middleware.RequestContext(r), alertingconfig.Config{
				SlackMaintenanceCalendarUTC: req.SlackMaintenanceCalendarUTC,
				EmailMaintenanceCalendarUTC: req.EmailMaintenanceCalendarUTC,
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.SystemAlertMaintenanceConfigResponse{
				Data: toOpenAPIConfig(cfg),
			}, nil
		}),
	)
}
