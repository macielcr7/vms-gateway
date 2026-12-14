package enginecallback

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	devicehealthsnapshot "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_snapshot"
	devicehealth "github.com/macielcr7/vms-gateway/internal/domain/repository/system/device_health_event"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

type storageChannelDTO struct {
	Channel   *uint32 `json:"channel"`
	Recording *bool   `json:"recording"`
	Expected  *bool   `json:"expected"`
}

type deviceStorageDTO struct {
	DvrID        *uint64              `json:"dvr_id"`
	ObservedAtMS *int64               `json:"observed_at_ms"`
	State        *string              `json:"state"`
	DiskCount    *uint32              `json:"disk_count"`
	FailedDisks  *uint32              `json:"failed_disks"`
	Channels     *[]storageChannelDTO `json:"channels"`
}

// PostInternalV1EngineStorage reports a recent DVR storage observation from the internal Engine route.
func (h Handler) PostInternalV1EngineStorage(c *gin.Context) {
	h.ctx.ServeInternalJSON(c, "gateway.internal.engine.storage", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req deviceStorageDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if req.DvrID == nil || req.ObservedAtMS == nil || req.State == nil || req.DiskCount == nil || req.FailedDisks == nil || req.Channels == nil {
			return 0, nil, middleware.MapError(interfaces.ErrInvalidArgument)
		}
		if len(*req.Channels) > devicehealthsnapshot.StorageMaxChannels {
			return 0, nil, middleware.MapError(interfaces.ErrInvalidArgument)
		}

		observedAt := time.UnixMilli(*req.ObservedAtMS).UTC()
		channels := make([]devicehealth.StorageChannel, 0, len(*req.Channels))
		for _, channel := range *req.Channels {
			if channel.Channel == nil || channel.Recording == nil || channel.Expected == nil {
				return 0, nil, middleware.MapError(interfaces.ErrInvalidArgument)
			}
			channels = append(channels, devicehealth.StorageChannel{
				Channel: *channel.Channel, Recording: *channel.Recording, Expected: *channel.Expected,
			})
		}

		signal := devicehealth.StorageSignal{
			DvrID: *req.DvrID,
			Storage: devicehealthsnapshot.DeviceStorage{
				State: *req.State, DiskCount: *req.DiskCount, FailedDisks: *req.FailedDisks, ObservedAt: observedAt,
			},
			Channels: channels,
		}
		count, err := h.ctx.Deps.SystemUC.ReportDeviceStorage(r.Context(), serviceRequestContext(r), signal)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, gin.H{"resolved_count": count}, nil
	})
}
