package dashboardsummary

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/service/system/videoperformance"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	"github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

// GetV1SystemVideoPerformance serves cached data without making the request path depend on the Engine.
func (h Handler) GetV1SystemVideoPerformance(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	h.ctx.ServeAuthJSON(c, "system.video_performance", "dashboard.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		data := performanceForScope(middleware.CondominiumID(r), performanceReaders{
			engine: h.ctx.Deps.VideoPerformance, playback: h.ctx.Deps.VideoPlayback,
		})
		return http.StatusOK, openapi.VideoPerformanceResponse{Data: data}, nil
	})
}

type performanceReaders struct {
	engine   func() videoperformance.Snapshot
	playback func() videoperformance.Playback
}

func (r performanceReaders) playbackData() *openapi.VideoPlayback {
	data := &openapi.VideoPlayback{Status: openapi.VideoPlaybackStatusDisabled}
	source := openapi.Go2rtc
	if r.playback == nil {
		return data
	}
	sample := r.playback()
	data.Source = &source
	if !sample.Available || sample.ObservedAt.IsZero() {
		data.Status = openapi.VideoPlaybackStatusUnavailable
		return data
	}
	data.Status = openapi.VideoPlaybackStatusReady
	if sample.Partial {
		data.Status = openapi.VideoPlaybackStatusPartial
	}
	data.Connections = &sample.Connections
	data.ObservedAt = &sample.ObservedAt
	return data
}

func performanceForScope(condominiumID uint64, readers performanceReaders) openapi.VideoPerformance {
	data := openapi.VideoPerformance{Samples: []openapi.VideoPerformanceSample{}}
	if condominiumID != 0 {
		data.Status = openapi.VideoPerformanceStatusScoped
		data.Playback = &openapi.VideoPlayback{Status: openapi.VideoPlaybackStatusScoped}
		return data
	}
	var snapshot videoperformance.Snapshot
	if readers.engine != nil {
		snapshot = readers.engine()
	}
	data.Playback = readers.playbackData()
	if readers.engine == nil {
		data.Status = openapi.VideoPerformanceStatusDisabled
		return data
	}
	data.Status = openapi.VideoPerformanceStatusUnavailable
	if snapshot.Available {
		data.Status = openapi.VideoPerformanceStatusReady
	}
	data.Samples = make([]openapi.VideoPerformanceSample, len(snapshot.Samples))
	for i, s := range snapshot.Samples {
		data.Samples[i] = openapi.VideoPerformanceSample{
			ObservedAt:              s.ObservedAt,
			UptimeSeconds:           s.UptimeSeconds,
			LiveStreams:             s.LiveStreams,
			AwaitingFirstSample:     s.AwaitingFirstSample,
			QualityFailuresTotal:    s.QualityFailuresTotal,
			BatchedWritesTotal:      s.BatchedWritesTotal,
			DropsTotal:              s.DropsTotal,
			SendFailuresTotal:       s.SendFailuresTotal,
			PreconfigDropsTotal:     s.PreconfigDropsTotal,
			BufferBytes:             s.BufferBytes,
			TrimEnabled:             s.TrimEnabled,
			TrimReleasedTotal:       s.TrimReleasedTotal,
			TrimUnchangedTotal:      s.TrimUnchangedTotal,
			TrimUnsupportedTotal:    s.TrimUnsupportedTotal,
			TrimLastDurationSeconds: s.TrimLastDurationSeconds,
		}
	}
	return data
}
