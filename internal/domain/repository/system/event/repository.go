package event

import (
	"context"
	"strings"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	evententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/event"
)

type ListFilter struct {
	State        *evententity.State
	Resolved     *bool
	Acknowledged *bool
	Severity     *alertentity.Severity
	Source       *string
	EventType    *string
	ResourceType *string
	ResourceID   *uint64
	Limit        uint32
	Offset       uint32
}

func (f ListFilter) Normalize() ListFilter {
	if f.Source != nil {
		value := strings.TrimSpace(*f.Source)
		f.Source = &value
	}
	if f.EventType != nil {
		value := strings.TrimSpace(*f.EventType)
		f.EventType = &value
	}
	if f.ResourceType != nil {
		value := strings.TrimSpace(*f.ResourceType)
		f.ResourceType = &value
	}
	return f
}

type Repository interface {
	ListEvents(ctx context.Context, rctx requestcontext.RequestContext, filter ListFilter) ([]evententity.Event, error)
	ListEventAcknowledgements(ctx context.Context, rctx requestcontext.RequestContext, eventID uint64) ([]evententity.Acknowledgement, error)
	AcknowledgeEvent(ctx context.Context, rctx requestcontext.RequestContext, eventID uint64, acknowledgedBy *uint64) (evententity.Event, bool, error)
	ResolveEvent(ctx context.Context, rctx requestcontext.RequestContext, eventID uint64) (evententity.Event, bool, error)
}
