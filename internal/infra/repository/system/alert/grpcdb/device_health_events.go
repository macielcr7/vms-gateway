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

func (r *Repository) ReportDeviceConnectivity(ctx context.Context, rctx requestcontext.RequestContext, signal devicehealtheventrepo.Signal) (uint32, error) {
	req := &systempb.ReportDeviceConnectivityRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		DvrId:   signal.DvrID, CameraId: signal.CameraID, Channel: signal.Channel, ObservedAt: timestamppb.New(signal.ObservedAt.UTC()),
	}
	report := r.client.System.ReportDeviceConnectivity
	if q := signal.Quality; q != nil {
		// A legacy server must reject a negative sample instead of treating it as connectivity.
		report = r.client.System.ReportDeviceVideoQuality
		req.Quality = &systempb.VideoQuality{State: q.State, Profile: q.Profile, Mode: q.Mode, Fps: q.FPS, BitrateKbps: q.BitrateKbps, DroppedPackets: q.DroppedPackets, WindowMs: q.WindowMS}
	}
	resp, err := report(ctx, req)
	if err != nil {
		return 0, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetResolvedCount(), nil
}

func (r *Repository) ReportDeviceStorage(ctx context.Context, rctx requestcontext.RequestContext, signal devicehealtheventrepo.StorageSignal) (uint32, error) {
	channels := make([]*systempb.StorageChannel, 0, len(signal.Channels))
	for _, channel := range signal.Channels {
		channels = append(channels, &systempb.StorageChannel{
			Channel: channel.Channel, Recording: channel.Recording, Expected: channel.Expected,
		})
	}
	resp, err := r.client.System.ReportDeviceStorage(ctx, &systempb.ReportDeviceStorageRequest{
		Context:    grpcdbshared.ToCommonRequestContext(rctx),
		DvrId:      signal.DvrID,
		ObservedAt: timestamppb.New(signal.Storage.ObservedAt.UTC()),
		Storage: &systempb.DeviceStorage{
			State: signal.Storage.State, DiskCount: signal.Storage.DiskCount, FailedDisks: signal.Storage.FailedDisks,
			Channels: channels,
		},
	})
	if err != nil {
		return 0, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetResolvedCount(), nil
}

func (r *Repository) ListDeviceHealthEvents(ctx context.Context, rctx requestcontext.RequestContext, filter devicehealtheventrepo.ListFilter) (devicehealtheventrepo.Page, error) {
	req := &systempb.ListSystemDeviceHealthEventsRequest{
		IncludeAvailability: filter.IncludeAvailability,
		Context:             grpcdbshared.ToCommonRequestContext(rctx),
		ResourceType:        filter.ResourceType,
		ResourceId:          filter.ResourceID,
		Severity:            severityPtrToProto(filter.Severity),
		Limit:               filter.Limit,
		Offset:              filter.Offset,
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
		return devicehealtheventrepo.Page{}, grpcdbshared.MapGRPCError(err)
	}

	out := make([]devicehealthevententity.Event, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		if item == nil {
			continue
		}
		mapped, err := toDomainDeviceHealthEvent(item)
		if err != nil {
			return devicehealtheventrepo.Page{}, err
		}
		out = append(out, mapped)
	}
	page := devicehealtheventrepo.Page{Items: out}
	if a := resp.GetAvailability(); a != nil && filter.IncludeAvailability {
		page.Availability = &devicehealtheventrepo.Availability{
			IncidentCount: a.IncidentCount, RepeatCount: a.RepeatCount, ResolvedCount: a.ResolvedCount, MeanResolutionSeconds: a.MeanResolutionSeconds,
			SampleCount: a.SampleCount, ValidSampleCount: a.ValidSampleCount, NoVideoCount: a.NoVideoCount, FrozenCount: a.FrozenCount,
			DroppedPackets: a.DroppedPackets, SampledAvailabilityPercent: a.SampledAvailabilityPercent, QualityPartial: a.QualityPartial,
		}
		if a.GetLastFailureAt().IsValid() {
			t := a.LastFailureAt.AsTime()
			page.Availability.LastFailureAt = &t
		}
		if a.GetLastResolutionAt().IsValid() {
			t := a.LastResolutionAt.AsTime()
			page.Availability.LastResolutionAt = &t
		}
	}
	return page, nil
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
