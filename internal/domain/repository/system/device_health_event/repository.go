package devicehealthevent

import (
	"context"
	"strings"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	devicehealthevententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_event"
)

type ListFilter struct {
	ResourceType string
	ResourceID   uint64
	Severity     *alertentity.Severity
	State        *devicehealthevententity.State
	EventType    *devicehealthevententity.EventType
	StartAt      *time.Time
	EndAt        *time.Time
	Limit        uint32
	Offset       uint32
}

func (f ListFilter) Normalize() ListFilter {
	f.ResourceType = strings.ToLower(strings.TrimSpace(f.ResourceType))
	return f
}

type Repository interface {
	ListDeviceHealthEvents(ctx context.Context, rctx requestcontext.RequestContext, filter ListFilter) ([]devicehealthevententity.Event, error)
}
