package enginecallback

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	healthsnapshot "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_snapshot"
	devicehealth "github.com/macielcr7/vms-gateway/internal/domain/repository/system/device_health_event"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

type videoQualityDTO struct {
	State          string   `json:"state"`
	Profile        string   `json:"profile"`
	Mode           string   `json:"mode"`
	FPS            *float64 `json:"fps"`
	BitrateKbps    *uint32  `json:"bitrate_kbps"`
	DroppedPackets *uint64  `json:"dropped_packets"`
	WindowMS       uint32   `json:"window_ms"`
}

type connectivityDTO struct {
	Quality      *videoQualityDTO `json:"quality"`
	DvrID        uint64           `json:"dvr_id"`
	CameraID     *uint64          `json:"camera_id"`
	Channel      *uint32          `json:"channel"`
	ObservedAtMS int64            `json:"observed_at_ms"`
}

// PostInternalV1EngineConnectivity forwards time-bounded observations from the internal Engine route.
func (h Handler) PostInternalV1EngineConnectivity(c *gin.Context) {
	h.reportSignal(c, "gateway.internal.engine.connectivity", false)
}

func (h Handler) PostInternalV1EngineVideoQuality(c *gin.Context) {
	h.reportSignal(c, "gateway.internal.engine.video_quality", true)
}

func (h Handler) reportSignal(c *gin.Context, operation string, requireQuality bool) {
	h.ctx.ServeInternalJSON(c, operation, func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req connectivityDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if (req.Quality != nil) != requireQuality {
			return 0, nil, middleware.MapError(interfaces.ErrInvalidArgument)
		}
		signal := devicehealth.Signal{
			DvrID: req.DvrID, CameraID: req.CameraID, Channel: req.Channel, ObservedAt: time.UnixMilli(req.ObservedAtMS).UTC(),
		}
		if q := req.Quality; q != nil {
			if q.FPS == nil || q.BitrateKbps == nil || q.DroppedPackets == nil {
				return 0, nil, middleware.MapError(interfaces.ErrInvalidArgument)
			}
			signal.Quality = &healthsnapshot.VideoQuality{State: q.State, Profile: q.Profile, Mode: q.Mode, FPS: *q.FPS, BitrateKbps: *q.BitrateKbps, DroppedPackets: *q.DroppedPackets, WindowMS: q.WindowMS, ObservedAt: signal.ObservedAt}
		}
		count, err := h.ctx.Deps.SystemUC.ReportDeviceConnectivity(r.Context(), serviceRequestContext(r), signal)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, gin.H{"resolved_count": count}, nil
	})
}
