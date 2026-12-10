package engine_routing_config

import (
	"net/http"

	"github.com/gin-gonic/gin"

	systemuc "github.com/macielcr7/vms-gateway/internal/application/usecase/system"
	engineroutingconfig "github.com/macielcr7/vms-gateway/internal/domain/entity/system/engine_routing_config"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

type updateRequestDTO struct {
	DrainingEngineIDs []string `json:"draining_engine_ids"`
	DrainingPodNames  []string `json:"draining_pod_names"`
}

type startEvacuationRequestDTO struct {
	EngineID string `json:"engine_id"`
	PodName  string `json:"pod_name"`
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (h Handler) GetV1SystemEngineRoutingDrainConfig(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.engine_routing.drain_config.get", "engine_routing.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		cfg, err := h.ctx.Deps.SystemUC.GetEngineRoutingDrainConfig(r.Context(), middleware.RequestContext(r))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.SystemEngineRoutingDrainConfigResponse{
			Data: toOpenAPIConfig(cfg),
		}, nil
	})
}

func (h Handler) GetV1SystemEngineRoutingDrainStatus(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.engine_routing.drain_status.get", "engine_routing.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		status, err := h.ctx.Deps.SystemUC.GetEngineRoutingDrainStatus(r.Context(), middleware.RequestContext(r))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.SystemEngineRoutingDrainStatusResponse{
			Data: toOpenAPIStatus(status),
		}, nil
	})
}

func (h Handler) PostV1SystemEngineRoutingDrainEvacuationStart(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.engine_routing.drain_evacuation.start", "engine_routing.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.engine_routing.drain_evacuation.start", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req startEvacuationRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			status, err := h.ctx.Deps.SystemUC.StartEngineRoutingEvacuation(r.Context(), middleware.RequestContext(r), systemuc.StartEngineRoutingEvacuationInput{
				EngineID: req.EngineID,
				PodName:  req.PodName,
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.SystemEngineRoutingDrainStatusResponse{
				Data: toOpenAPIStatus(status),
			}, nil
		}),
	)
}

func (h Handler) PostV1SystemEngineRoutingDrainEvacuationFinish(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.engine_routing.drain_evacuation.finish", "engine_routing.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.engine_routing.drain_evacuation.finish", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req startEvacuationRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			status, err := h.ctx.Deps.SystemUC.FinishEngineRoutingEvacuation(r.Context(), middleware.RequestContext(r), systemuc.FinishEngineRoutingEvacuationInput{
				EngineID: req.EngineID,
				PodName:  req.PodName,
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.SystemEngineRoutingDrainStatusResponse{
				Data: toOpenAPIStatus(status),
			}, nil
		}),
	)
}

func (h Handler) PostV1SystemEngineRoutingDrainEvacuationAbort(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.engine_routing.drain_evacuation.abort", "engine_routing.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.engine_routing.drain_evacuation.abort", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req startEvacuationRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			status, err := h.ctx.Deps.SystemUC.AbortEngineRoutingEvacuation(r.Context(), middleware.RequestContext(r), systemuc.AbortEngineRoutingEvacuationInput{
				EngineID: req.EngineID,
				PodName:  req.PodName,
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.SystemEngineRoutingDrainStatusResponse{
				Data: toOpenAPIStatus(status),
			}, nil
		}),
	)
}

func (h Handler) PostV1SystemEngineRoutingDrainEvacuationAdvance(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.engine_routing.drain_evacuation.advance", "engine_routing.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.engine_routing.drain_evacuation.advance", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req startEvacuationRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			out, err := h.ctx.Deps.SystemUC.AdvanceEngineRoutingEvacuation(r.Context(), middleware.RequestContext(r), systemuc.AdvanceEngineRoutingEvacuationInput{
				EngineID: req.EngineID,
				PodName:  req.PodName,
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.SystemEngineRoutingDrainEvacuationAdvanceResponse{
				Data:           toOpenAPIStatus(out.Status),
				ExecutedAction: openapi.SystemEngineRoutingDrainEvacuationAdvanceResponseExecutedAction(out.ExecutedAction),
			}, nil
		}),
	)
}

func (h Handler) PostV1SystemEngineRoutingDrainEvacuationReadyForStop(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.engine_routing.drain_evacuation.ready_for_stop", "engine_routing.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.engine_routing.drain_evacuation.ready_for_stop", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req startEvacuationRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			status, err := h.ctx.Deps.SystemUC.MarkEngineRoutingEvacuationReadyForStop(r.Context(), middleware.RequestContext(r), systemuc.MarkEngineRoutingEvacuationReadyForStopInput{
				EngineID: req.EngineID,
				PodName:  req.PodName,
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.SystemEngineRoutingDrainStatusResponse{
				Data: toOpenAPIStatus(status),
			}, nil
		}),
	)
}

func (h Handler) PutV1SystemEngineRoutingDrainConfig(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.engine_routing.drain_config.update", "engine_routing.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.engine_routing.drain_config.update", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req updateRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			cfg, err := h.ctx.Deps.SystemUC.UpdateEngineRoutingDrainConfig(r.Context(), middleware.RequestContext(r), engineroutingconfig.Config{
				DrainingEngineIDs: req.DrainingEngineIDs,
				DrainingPodNames:  req.DrainingPodNames,
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.SystemEngineRoutingDrainConfigResponse{
				Data: toOpenAPIConfig(cfg),
			}, nil
		}),
	)
}
