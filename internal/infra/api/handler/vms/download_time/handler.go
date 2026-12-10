package downloadtime

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	vmsopsuc "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/vms/time_range"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	vmsshared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

type Handler struct {
	ctx *shared.Context
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

type downloadTimeRequestDTO struct {
	Cameras []downloadTimeItemDTO `json:"cameras" valid:"required"`
}

type downloadTimeItemDTO struct {
	CameraID  int64     `json:"camera_id" valid:"required~must be greater than 0,positive"`
	StartTime time.Time `json:"start_time" valid:"required"`
	EndTime   time.Time `json:"end_time" valid:"required"`
}

func (h Handler) PostV1VmsDvrDvrIdDownloadTimeStart(c *gin.Context, dvrId int64) {
	policy := vmsshared.ReplayDvrBatch(dvrId, h.ctx.Deps.VmsUC)
	h.ctx.ServeAuthJSON(c, "gateway.download_time.start", "replays.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.download_time.start", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				DvrID int64 `json:"dvr_id" valid:"required~must be greater than 0,positive"`
			}{DvrID: dvrId}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req downloadTimeRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := shared.ValidateStruct(&req); httpErr != nil {
				return 0, nil, httpErr
			}

			if httpErr := shared.ValidateBatchItemCount("cameras", len(req.Cameras)); httpErr != nil {
				return 0, nil, httpErr
			}
			items := make([]vmsopsuc.DownloadTimeItem, 0, len(req.Cameras))
			for i := range req.Cameras {
				it := &req.Cameras[i]
				if httpErr := shared.ValidateStruct(it); httpErr != nil {
					return 0, nil, shared.PrefixValidationError(fmt.Sprintf("cameras[%d]", i), httpErr)
				}

				tr, err := timerange.NewTimeRange(it.StartTime, it.EndTime)
				if err != nil {
					return 0, nil, shared.ValidationFailed([]shared.ValidationDetail{{
						Field:   fmt.Sprintf("cameras[%d].time_range", i),
						Message: err.Error(),
					}})
				}
				items = append(items, vmsopsuc.DownloadTimeItem{CameraID: uint64(it.CameraID), TimeRange: tr})
			}

			results, err := h.ctx.Deps.VmsUC.DownloadTime(
				r.Context(),
				middleware.RequestContext(r),
				uint64(dvrId),
				middleware.UserID(r),
				items,
			)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, vmsshared.ToOpenAPIBatchResponse(r, results), nil
		}),
	)
}
