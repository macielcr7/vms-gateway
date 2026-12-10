package media_conversion_config

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	appinterfaces "github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	mediaconversionconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/media_conversion_config"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

type updateRequestDTO struct {
	AutoConversionEnabled bool `json:"auto_conversion_enabled"`
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (h Handler) GetV1SystemMediaConversionConfig(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.media_conversion.get", "media_conversion_config.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		cfg, err := h.ctx.Deps.SystemUC.GetMediaConversionConfig(r.Context(), middleware.RequestContext(r))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.SystemMediaConversionConfigResponse{
			Data: toOpenAPIConfig(cfg),
		}, nil
	})
}

func (h Handler) PutV1SystemMediaConversionConfig(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.media_conversion.update", "media_conversion_config.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.media_conversion.update", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req updateRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			cfg, err := h.ctx.Deps.SystemUC.UpdateMediaConversionConfig(r.Context(), middleware.RequestContext(r), mediaconversionconfig.Config{
				AutoConversionEnabled: req.AutoConversionEnabled,
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			h.notifyEnginesMediaConversionConfig(r, cfg.AutoConversionEnabled)

			return http.StatusOK, openapi.SystemMediaConversionConfigResponse{
				Data: toOpenAPIConfig(cfg),
			}, nil
		}),
	)
}

func (h Handler) notifyEnginesMediaConversionConfig(r *http.Request, enabled bool) {
	if h.ctx.Deps.MediaConversionConfigNotifier == nil {
		return
	}

	notifyCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
	defer cancel()
	rctx := middleware.RequestContext(r)
	err := h.ctx.Deps.MediaConversionConfigNotifier.NotifyMediaConversionConfig(
		notifyCtx,
		rctx,
		appinterfaces.MediaConversionConfigUpdateInput{AutoConversionEnabled: enabled},
	)
	if err == nil {
		return
	}

	normalized := rctx.Normalize()
	slog.Warn(
		"failed to notify engines about media conversion config update",
		"event", "GATEWAY_MEDIA_CONVERSION_CONFIG_NOTIFY_FAILED",
		"error", err,
		"correlation_id", normalized.CorrelationID,
		"auto_conversion_enabled", enabled,
	)
}
