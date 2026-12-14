package system

import (
	"context"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	devicehealthsnapshot "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_snapshot"
	devicehealtheventrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/device_health_event"
)

// ReportDeviceStorage accepts a recent, authenticated Engine storage observation for one DVR.
func (u Usecase) ReportDeviceStorage(ctx context.Context, rctx requestcontext.RequestContext, signal devicehealtheventrepo.StorageSignal) (uint32, error) {
	if rctx.SourceService != "vms-engine" || signal.DvrID == 0 || !signal.Storage.IsValid() ||
		len(signal.Channels) > devicehealthsnapshot.StorageMaxChannels {
		return 0, interfaces.ErrInvalidArgument
	}

	seen := make(map[uint32]struct{}, len(signal.Channels))
	for _, channel := range signal.Channels {
		if channel.Channel > devicehealthsnapshot.StorageMaxChannel {
			return 0, interfaces.ErrInvalidArgument
		}
		if _, exists := seen[channel.Channel]; exists {
			return 0, interfaces.ErrInvalidArgument
		}
		seen[channel.Channel] = struct{}{}
	}

	age := time.Since(signal.Storage.ObservedAt)
	if age < 0 || age > 90*time.Second {
		return 0, interfaces.ErrInvalidArgument
	}
	if u.Storage == nil {
		return 0, interfaces.ErrUnavailable
	}
	return u.Storage.ReportDeviceStorage(ctx, rctx, signal)
}
