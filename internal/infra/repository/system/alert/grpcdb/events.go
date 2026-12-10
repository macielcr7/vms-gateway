package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	evententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/event"
	eventrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/event"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
)

func (r *Repository) ListEvents(ctx context.Context, rctx requestcontext.RequestContext, filter eventrepo.ListFilter) ([]evententity.Event, error) {
	resp, err := r.client.System.ListSystemEvents(ctx, &systempb.ListSystemEventsRequest{
		Context:      grpcdbshared.ToCommonRequestContext(rctx),
		State:        eventStatePtrToProto(filter.State),
		Resolved:     filter.Resolved,
		Acknowledged: filter.Acknowledged,
		Severity:     severityPtrToProto(filter.Severity),
		Source:       filter.Source,
		EventType:    filter.EventType,
		ResourceType: filter.ResourceType,
		ResourceId:   filter.ResourceID,
		Limit:        filter.Limit,
		Offset:       filter.Offset,
	})
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}

	out := make([]evententity.Event, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		if item == nil {
			continue
		}
		out = append(out, toDomainEvent(item))
	}
	return out, nil
}

func (r *Repository) ListEventAcknowledgements(ctx context.Context, rctx requestcontext.RequestContext, eventID uint64) ([]evententity.Acknowledgement, error) {
	resp, err := r.client.System.ListSystemEventAcknowledgements(ctx, &systempb.ListSystemEventAcknowledgementsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		EventId: eventID,
	})
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}

	out := make([]evententity.Acknowledgement, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		if item == nil {
			continue
		}
		out = append(out, toDomainEventAcknowledgement(item))
	}
	return out, nil
}

func (r *Repository) AcknowledgeEvent(ctx context.Context, rctx requestcontext.RequestContext, eventID uint64, acknowledgedBy *uint64) (evententity.Event, bool, error) {
	resp, err := r.client.System.AcknowledgeSystemEvent(ctx, &systempb.AcknowledgeSystemEventRequest{
		Context:        grpcdbshared.ToCommonRequestContext(rctx),
		EventId:        eventID,
		AcknowledgedBy: acknowledgedBy,
	})
	if err != nil {
		return evententity.Event{}, false, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetEvent() == nil {
		return evententity.Event{}, false, fmt.Errorf("missing event in response")
	}
	return toDomainEvent(resp.GetEvent()), resp.GetUpdated(), nil
}

func (r *Repository) ResolveEvent(ctx context.Context, rctx requestcontext.RequestContext, eventID uint64) (evententity.Event, bool, error) {
	resp, err := r.client.System.ResolveSystemEvent(ctx, &systempb.ResolveSystemEventRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		EventId: eventID,
	})
	if err != nil {
		return evententity.Event{}, false, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetEvent() == nil {
		return evententity.Event{}, false, fmt.Errorf("missing event in response")
	}
	return toDomainEvent(resp.GetEvent()), resp.GetUpdated(), nil
}

func toDomainEvent(in *systempb.SystemEvent) evententity.Event {
	if in == nil {
		return evententity.Event{}
	}
	return evententity.Event{
		ID:             in.GetId(),
		AlertID:        in.GetAlertId(),
		EventType:      in.GetEventType(),
		Severity:       severityFromProto(in.GetSeverity()),
		Title:          in.GetTitle(),
		Message:        in.GetMessage(),
		Source:         in.GetSource(),
		ResourceType:   in.ResourceType,
		ResourceID:     in.ResourceId,
		State:          eventStateFromProto(in.GetState()),
		AcknowledgedBy: in.AcknowledgedBy,
		AcknowledgedAt: tsPtr(in.GetAcknowledgedAt()),
		ResolvedAt:     tsPtr(in.GetResolvedAt()),
		CreatedAt:      grpcdbshared.TsToTime(in.GetCreatedAt()),
		UpdatedAt:      grpcdbshared.TsToTime(in.GetUpdatedAt()),
	}
}

func toDomainEventAcknowledgement(in *systempb.SystemEventAcknowledgement) evententity.Acknowledgement {
	if in == nil {
		return evententity.Acknowledgement{}
	}
	return evententity.Acknowledgement{
		ID:                   in.GetId(),
		EventID:              in.GetEventId(),
		AlertID:              in.GetAlertId(),
		AcknowledgedBy:       in.AcknowledgedBy,
		AcknowledgedUsername: in.AcknowledgedUsername,
		AcknowledgedFullName: in.AcknowledgedFullName,
		AcknowledgedAt:       grpcdbshared.TsToTime(in.GetAcknowledgedAt()),
		CreatedAt:            grpcdbshared.TsToTime(in.GetCreatedAt()),
	}
}

func eventStateFromProto(value systempb.SystemEventState) evententity.State {
	switch value {
	case systempb.SystemEventState_SYSTEM_EVENT_STATE_NEW:
		return evententity.StateNew
	case systempb.SystemEventState_SYSTEM_EVENT_STATE_ACKNOWLEDGED:
		return evententity.StateAcknowledged
	case systempb.SystemEventState_SYSTEM_EVENT_STATE_RESOLVED:
		return evententity.StateResolved
	default:
		return ""
	}
}

func eventStateToProto(value evententity.State) systempb.SystemEventState {
	switch value {
	case evententity.StateNew:
		return systempb.SystemEventState_SYSTEM_EVENT_STATE_NEW
	case evententity.StateAcknowledged:
		return systempb.SystemEventState_SYSTEM_EVENT_STATE_ACKNOWLEDGED
	case evententity.StateResolved:
		return systempb.SystemEventState_SYSTEM_EVENT_STATE_RESOLVED
	default:
		return systempb.SystemEventState_SYSTEM_EVENT_STATE_UNSPECIFIED
	}
}

func eventStatePtrToProto(value *evententity.State) *systempb.SystemEventState {
	if value == nil {
		return nil
	}
	out := eventStateToProto(*value)
	return &out
}
