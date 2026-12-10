package app

import (
	"context"
	"fmt"
	"log"
	"time"

	vmsopsuc "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	"github.com/macielcr7/vms-gateway/internal/infra/service/shared/metrics"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
)

func startLiveStreamCleanup(ctx context.Context, uc vmsopsuc.Usecase, interval time.Duration, batchSize uint32, collector *metrics.Collector) <-chan struct{} {
	done := make(chan struct{})
	if interval <= 0 || batchSize == 0 {
		close(done)
		return done
	}

	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		defer close(done)

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				correlationID := fmt.Sprintf("vms-gateway-cleanup-%d", time.Now().UTC().UnixNano())
				runCtx := middleware.WithCorrelationID(ctx, correlationID)
				runCtx, span := otel.Tracer("vms-gateway/live-stream-cleanup").Start(runCtx, "live_stream_cleanup")
				span.SetAttributes(attribute.String("correlation_id", correlationID))
				out, err := uc.CleanupExpiredStreamSessions(runCtx, requestcontext.RequestContext{
					CorrelationID: correlationID,
					SourceService: "vms-gateway-cleanup",
				}, batchSize)
				if err != nil {
					span.RecordError(err)
					span.SetStatus(otelcodes.Error, err.Error())
				}
				span.End()
				if collector != nil {
					collector.LiveCleanupResult("expired", out.ExpiredSessions)
					collector.LiveCleanupResult("deleted", out.DeletedSessions)
					collector.LiveCleanupResult("stopped", out.StoppedCameras)
					collector.LiveCleanupResult("deferred", out.DeferredCameras)
					collector.LiveCleanupResult("failed", out.FailedCameras)
					collector.LiveCleanupResult("pruned", out.PrunedSessions)
					collector.LiveCleanupOldest(out.OldestObservedAge)
				}
				if err != nil {
					log.Printf("live_stream_cleanup error: %v", err)
				}
				if out.ExpiredSessions == 0 && out.DeletedSessions == 0 && out.StoppedCameras == 0 {
					continue
				}
				log.Printf(
					"live_stream_cleanup expired_sessions=%d deleted_sessions=%d stopped_cameras=%d deferred_cameras=%d failed_cameras=%d pruned_sessions=%d oldest_observed_age=%s",
					out.ExpiredSessions,
					out.DeletedSessions,
					out.StoppedCameras,
					out.DeferredCameras,
					out.FailedCameras,
					out.PrunedSessions,
					out.OldestObservedAge,
				)
			}
		}
	}()
	return done
}
