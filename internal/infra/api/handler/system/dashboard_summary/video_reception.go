package dashboardsummary

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/application/service/system/videoreception"
	reception "github.com/macielcr7/vms-gateway/internal/domain/entity/system/video_reception"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	"github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func (h Handler) PostV1SystemVideoReception(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	h.ctx.ServeAuthJSON(c, "system.video_reception.report", "live.manage", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var batch openapi.VideoReceptionBatch
		if err := shared.DecodeJSON(r.Body, &batch); err != nil {
			return 0, nil, err
		}
		if len(batch.Items) > videoreception.MaxBatch {
			return 0, nil, middleware.MapError(interfaces.ErrInvalidArgument)
		}
		samples := make([]reception.Sample, len(batch.Items))
		for i, item := range batch.Items {
			if item.SessionId <= 0 || item.CameraId <= 0 {
				return 0, nil, middleware.MapError(interfaces.ErrInvalidArgument)
			}
			samples[i] = reception.Sample{SessionID: uint64(item.SessionId), CameraID: uint64(item.CameraId), Profile: string(item.Profile),
				Received: item.Received, Lost: item.Lost, DurationMS: item.DurationMs, ObservedAt: item.ObservedAt.UTC()}
		}
		count, err := h.ctx.Deps.VideoReception.Report(r.Context(), middleware.RequestContext(r), samples)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		var response openapi.VideoReceptionResponse
		response.Data.Accepted = count
		return http.StatusOK, response, nil
	})
}

func (h Handler) GetV1SystemVideoReception(c *gin.Context, params openapi.GetV1SystemVideoReceptionParams) {
	c.Header("Cache-Control", "private, no-store")
	h.ctx.ServeAuthJSON(c, "system.video_reception.list", "alerts.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if params.CameraId <= 0 {
			return 0, nil, middleware.MapError(interfaces.ErrInvalidArgument)
		}
		history, err := h.ctx.Deps.VideoReception.List(r.Context(), middleware.RequestContext(r), uint64(params.CameraId), int(params.Days))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		var response openapi.VideoReceptionHistoryResponse
		response.Data.AlertOpen = history.AlertOpen
		response.Data.Items = make([]openapi.VideoReceptionHour, len(history.Items))
		for i, hour := range history.Items {
			response.Data.Items[i] = openapi.VideoReceptionHour{HourStart: hour.HourStart.UTC(), LastObservedAt: hour.LastObservedAt.UTC(), Profile: openapi.VideoReceptionHourProfile(hour.Profile),
				Windows: hour.Windows, Received: hour.Received, Lost: hour.Lost, LossWindows: hour.LossWindows}
		}
		return http.StatusOK, response, nil
	})
}
