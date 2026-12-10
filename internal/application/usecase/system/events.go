package system

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	evententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/event"
	eventrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/event"
)

func (u Usecase) ListEvents(ctx context.Context, rctx requestcontext.RequestContext, filter eventrepo.ListFilter) ([]evententity.Event, error) {
	if u.Events == nil {
		return nil, interfaces.ErrUnavailable
	}

	filter = filter.Normalize()
	if filter.State != nil && !filter.State.IsValid() {
		return nil, interfaces.ErrInvalidArgument
	}
	if filter.Severity != nil && !filter.Severity.IsValid() {
		return nil, interfaces.ErrInvalidArgument
	}
	if filter.Source != nil && *filter.Source == "" {
		return nil, interfaces.ErrInvalidArgument
	}
	if filter.EventType != nil && *filter.EventType == "" {
		return nil, interfaces.ErrInvalidArgument
	}
	if (filter.ResourceType == nil) != (filter.ResourceID == nil) {
		return nil, interfaces.ErrInvalidArgument
	}
	if filter.ResourceType != nil && *filter.ResourceType == "" {
		return nil, interfaces.ErrInvalidArgument
	}
	switch {
	case filter.Limit == 0:
		filter.Limit = defaultListLimit
	case filter.Limit > maxListLimit:
		return nil, interfaces.ErrInvalidArgument
	}

	return u.Events.ListEvents(ctx, rctx, filter)
}

func (u Usecase) AcknowledgeEvent(ctx context.Context, rctx requestcontext.RequestContext, eventID uint64) (evententity.Event, bool, error) {
	if u.Events == nil {
		return evententity.Event{}, false, interfaces.ErrUnavailable
	}
	if eventID == 0 {
		return evententity.Event{}, false, interfaces.ErrInvalidArgument
	}

	var acknowledgedBy *uint64
	if rctx.UserID != 0 {
		acknowledgedBy = &rctx.UserID
	}

	return u.Events.AcknowledgeEvent(ctx, rctx, eventID, acknowledgedBy)
}

func (u Usecase) ListEventAcknowledgements(ctx context.Context, rctx requestcontext.RequestContext, eventID uint64) ([]evententity.Acknowledgement, error) {
	if u.Events == nil {
		return nil, interfaces.ErrUnavailable
	}
	if eventID == 0 {
		return nil, interfaces.ErrInvalidArgument
	}

	return u.Events.ListEventAcknowledgements(ctx, rctx, eventID)
}

func (u Usecase) ResolveEvent(ctx context.Context, rctx requestcontext.RequestContext, eventID uint64) (evententity.Event, bool, error) {
	if u.Events == nil {
		return evententity.Event{}, false, interfaces.ErrUnavailable
	}
	if eventID == 0 {
		return evententity.Event{}, false, interfaces.ErrInvalidArgument
	}

	return u.Events.ResolveEvent(ctx, rctx, eventID)
}
