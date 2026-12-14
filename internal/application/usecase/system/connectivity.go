package system

import (
	"context"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	devicehealth "github.com/macielcr7/vms-gateway/internal/domain/repository/system/device_health_event"
)

// ReportDeviceConnectivity accepts only Engine observations for one DVR or a specific channel.
func (u Usecase) ReportDeviceConnectivity(ctx context.Context, rctx requestcontext.RequestContext, signal devicehealth.Signal) (uint32, error) {
	if rctx.SourceService != "vms-engine" || signal.DvrID == 0 || signal.ObservedAt.IsZero() ||
		(signal.CameraID == nil) != (signal.Channel == nil) || (signal.CameraID != nil && *signal.CameraID == 0) {
		return 0, interfaces.ErrInvalidArgument
	}
	if q := signal.Quality; q != nil && (signal.CameraID == nil || !q.IsValid()) {
		return 0, interfaces.ErrInvalidArgument
	}
	age := time.Since(signal.ObservedAt)
	if age < 0 || age > 90*time.Second {
		return 0, interfaces.ErrInvalidArgument
	}
	if u.Connectivity == nil {
		return 0, interfaces.ErrUnavailable
	}
	return u.Connectivity.ReportDeviceConnectivity(ctx, rctx, signal)
}
