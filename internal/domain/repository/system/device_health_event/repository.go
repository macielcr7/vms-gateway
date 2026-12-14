package devicehealthevent

import (
	"context"
	"strings"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	devicehealthevententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_event"
	healthsnapshot "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_snapshot"
)

type ListFilter struct {
	IncludeAvailability bool
	ResourceType        string
	ResourceID          uint64
	Severity            *alertentity.Severity
	State               *devicehealthevententity.State
	EventType           *devicehealthevententity.EventType
	StartAt             *time.Time
	EndAt               *time.Time
	Limit               uint32
	Offset              uint32
}

func (f ListFilter) Normalize() ListFilter {
	f.ResourceType = strings.ToLower(strings.TrimSpace(f.ResourceType))
	return f
}

type Repository interface {
	ListDeviceHealthEvents(ctx context.Context, rctx requestcontext.RequestContext, filter ListFilter) (Page, error)
}

type Page struct {
	Items        []devicehealthevententity.Event
	Availability *Availability
}

type Availability struct {
	SampleCount, ValidSampleCount, NoVideoCount, FrozenCount, DroppedPackets uint64
	SampledAvailabilityPercent                                               *float64
	QualityPartial                                                           bool
	IncidentCount, RepeatCount, ResolvedCount                                uint64
	MeanResolutionSeconds                                                    *float64
	LastFailureAt, LastResolutionAt                                          *time.Time
}

type Signal struct {
	Quality    *healthsnapshot.VideoQuality
	DvrID      uint64
	CameraID   *uint64
	Channel    *uint32
	ObservedAt time.Time
}

type ConnectivityReporter interface {
	ReportDeviceConnectivity(context.Context, requestcontext.RequestContext, Signal) (uint32, error)
}

type StorageChannel struct {
	Channel   uint32
	Recording bool
	Expected  bool
}

type StorageSignal struct {
	Storage  healthsnapshot.DeviceStorage
	DvrID    uint64
	Channels []StorageChannel
}

type StorageReporter interface {
	ReportDeviceStorage(context.Context, requestcontext.RequestContext, StorageSignal) (uint32, error)
}
