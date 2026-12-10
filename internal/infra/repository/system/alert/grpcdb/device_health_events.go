package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	devicehealthevententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_event"
	devicehealtheventrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/device_health_event"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (r *Repository) ListDeviceHealthEvents(ctx context.Context, rctx requestcontext.RequestContext, filter devicehealtheventrepo.ListFilter) ([]devicehealthevententity.Event, error) {
	req := &systempb.ListSystemDeviceHealthEventsRequest{
		Context:      grpcdbshared.ToCommonRequestContext(rctx),
		ResourceType: filter.ResourceType,
		ResourceId:   filter.ResourceID,
		Severity:     severityPtrToProto(filter.Severity),
		Limit:        filter.Limit,
		Offset:       filter.Offset,
	}
	if filter.State != nil {
		value := string(*filter.State)
		req.State = &value
	}
	if filter.EventType != nil {
		value := string(*filter.EventType)
		req.EventType = &value
	}
	if filter.StartAt != nil {
		req.StartAt = timestamppb.New(filter.StartAt.UTC())
	}
	if filter.EndAt != nil {
		req.EndAt = timestamppb.New(filter.EndAt.UTC())
	}

	resp, err := r.client.System.ListSystemDeviceHealthEvents(ctx, req)
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}

	out := make([]devicehealthevententity.Event, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		if item == nil {
			continue
		}
		mapped, err := toDomainDeviceHealthEvent(item)
		if err != nil {
			return nil, err
		}
		out = append(out, mapped)
	}
	return out, nil
}

func toDomainDeviceHealthEvent(in *systempb.SystemDeviceHealthEvent) (devicehealthevententity.Event, error) {
	if in == nil {
		return devicehealthevententity.Event{}, fmt.Errorf("missing device health event in response")
	}

	eventType := devicehealthevententity.EventType(in.GetEventType())
	if !eventType.IsValid() {
		return devicehealthevententity.Event{}, fmt.Errorf("invalid device health event type: %q", in.GetEventType())
	}
	state := devicehealthevententity.State(in.GetState())
	if !state.IsValid() {
		return devicehealthevententity.Event{}, fmt.Errorf("invalid device health event state: %q", in.GetState())
	}

	item := devicehealthevententity.Event{
		ID:                in.GetId(),
		AlertID:           in.GetAlertId(),
		AlertType:         in.GetAlertType(),
		EventType:         eventType,
		State:             state,
		Severity:          severityFromProto(in.GetSeverity()),
		Title:             in.GetTitle(),
		Message:           in.GetMessage(),
		Source:            in.GetSource(),
		ResourceType:      in.GetResourceType(),
		ResourceID:        in.GetResourceId(),
		AlertAcknowledged: in.GetAlertAcknowledged(),
		AlertResolved:     in.GetAlertResolved(),
		OccurredAt:        grpcdbshared.TsToTime(in.GetOccurredAt()),
	}
	if in.AcknowledgedBy != nil {
		value := in.GetAcknowledgedBy()
		item.AcknowledgedBy = &value
	}
	if item.Severity != "" && !item.Severity.IsValid() {
		return devicehealthevententity.Event{}, fmt.Errorf("invalid device health event severity: %q", in.GetSeverity().String())
	}
	return item, nil
}

var _ devicehealtheventrepo.Repository = (*Repository)(nil)
