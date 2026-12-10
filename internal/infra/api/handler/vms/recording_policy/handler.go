package recordingpolicy

import (
	"net/http"

	"github.com/gin-gonic/gin"

	recordingpolicyentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

type updateRequestDTO struct {
	RetentionDays int `json:"retention_days"`
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (h Handler) GetV1VmsRecordingPolicy(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.recording_policy.get", "recording_schedules.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		cfg, err := h.ctx.Deps.VmsUC.GetRecordingPolicy(r.Context(), middleware.RequestContext(r))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.RecordingPolicyResponse{
			Data: toOpenAPIConfig(cfg),
		}, nil
	})
}

func (h Handler) PutV1VmsRecordingPolicy(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.recording_policy.update", "recording_schedules.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.recording_policy.update", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req updateRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := shared.ValidateStruct(struct {
				RetentionDays int `json:"retention_days" valid:"required~must be greater than 0,range(1|3650)"`
			}{RetentionDays: req.RetentionDays}); httpErr != nil {
				return 0, nil, httpErr
			}

			cfg, err := h.ctx.Deps.VmsUC.UpdateRecordingPolicy(r.Context(), middleware.RequestContext(r), recordingpolicyentity.Config{
				RetentionDays: uint32(req.RetentionDays),
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.RecordingPolicyResponse{
				Data: toOpenAPIConfig(cfg),
			}, nil
		}),
	)
}

func toOpenAPIConfig(cfg recordingpolicyentity.Config) openapi.RecordingPolicy {
	return openapi.RecordingPolicy{
		RetentionDays: int(cfg.RetentionDays),
	}
}
