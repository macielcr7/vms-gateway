package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	devicehealthsnapshotentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_snapshot"
	devicehealthsnapshotrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/device_health_snapshot"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) GetDeviceHealthSnapshots(ctx context.Context, rctx requestcontext.RequestContext, refs []devicehealthsnapshotentity.Ref) ([]devicehealthsnapshotentity.Snapshot, error) {
	reqRefs := make([]*systempb.SystemDeviceHealthSnapshotRef, 0, len(refs))
	for _, ref := range refs {
		reqRefs = append(reqRefs, &systempb.SystemDeviceHealthSnapshotRef{
			ResourceType: ref.ResourceType,
			ResourceId:   ref.ResourceID,
		})
	}

	resp, err := r.client.System.GetSystemDeviceHealthSnapshots(ctx, &systempb.GetSystemDeviceHealthSnapshotsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Refs:    reqRefs,
	})
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}

	out := make([]devicehealthsnapshotentity.Snapshot, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		mapped, err := toDomainSnapshot(item)
		if err != nil {
			return nil, err
		}
		out = append(out, mapped)
	}
	return out, nil
}

func (r *Repository) UpsertDeviceHealthSnapshots(ctx context.Context, rctx requestcontext.RequestContext, items []devicehealthsnapshotentity.Snapshot) ([]devicehealthsnapshotentity.Snapshot, error) {
	reqItems := make([]*systempb.SystemDeviceHealthSnapshotInput, 0, len(items))
	for _, item := range items {
		reqItems = append(reqItems, &systempb.SystemDeviceHealthSnapshotInput{
			ResourceType:            item.ResourceType,
			ResourceId:              item.ResourceID,
			Name:                    item.Name,
			Status:                  item.Status,
			Source:                  string(item.Source),
			Manufacturer:            item.Manufacturer,
			Model:                   item.Model,
			SerialNumber:            item.SerialNumber,
			FirmwareVersion:         item.FirmwareVersion,
			DvrId:                   item.DvrID,
			Channel:                 item.Channel,
			RecordingEnabled:        item.RecordingEnabled,
			StreamingEnabled:        item.StreamingEnabled,
			ContinuousStreamEnabled: item.ContinuousStreamEnabled,
		})
	}

	resp, err := r.client.System.UpsertSystemDeviceHealthSnapshots(ctx, &systempb.UpsertSystemDeviceHealthSnapshotsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Items:   reqItems,
	})
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}

	out := make([]devicehealthsnapshotentity.Snapshot, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		mapped, err := toDomainSnapshot(item)
		if err != nil {
			return nil, err
		}
		out = append(out, mapped)
	}
	return out, nil
}

func toDomainSnapshot(in *systempb.SystemDeviceHealthSnapshot) (devicehealthsnapshotentity.Snapshot, error) {
	if in == nil {
		return devicehealthsnapshotentity.Snapshot{}, fmt.Errorf("missing device health snapshot in response")
	}
	item := devicehealthsnapshotentity.Snapshot{
		VideoDegradationOpen:    in.VideoDegradationOpen,
		ConnectivityAlertOpen:   in.ConnectivityAlertOpen,
		ID:                      in.GetId(),
		ResourceType:            in.GetResourceType(),
		ResourceID:              in.GetResourceId(),
		Name:                    in.GetName(),
		Status:                  in.GetStatus(),
		Source:                  devicehealthsnapshotentity.Source(in.GetSource()),
		Manufacturer:            in.Manufacturer,
		Model:                   in.Model,
		SerialNumber:            in.SerialNumber,
		FirmwareVersion:         in.FirmwareVersion,
		DvrID:                   in.DvrId,
		Channel:                 in.Channel,
		RecordingEnabled:        in.RecordingEnabled,
		StreamingEnabled:        in.StreamingEnabled,
		ContinuousStreamEnabled: in.ContinuousStreamEnabled,
		CapturedAt:              grpcdbshared.TsToTime(in.GetCapturedAt()),
	}.Normalize()
	if q := in.GetQuality(); q != nil && q.GetObservedAt().IsValid() {
		item.Quality = &devicehealthsnapshotentity.VideoQuality{
			State: q.State, Profile: q.Profile, Mode: q.Mode, FPS: q.Fps, BitrateKbps: q.BitrateKbps,
			DroppedPackets: q.DroppedPackets, WindowMS: q.WindowMs, ObservedAt: q.ObservedAt.AsTime(),
		}
	}
	if storage := in.GetStorage(); storage != nil {
		observedAt := storage.GetObservedAt()
		if observedAt != nil && observedAt.IsValid() {
			item.Storage = &devicehealthsnapshotentity.DeviceStorage{
				State: storage.GetState(), DiskCount: storage.GetDiskCount(), FailedDisks: storage.GetFailedDisks(),
				ObservedAt: observedAt.AsTime(), LastConclusiveState: storage.LastConclusiveState, RecoveryBlocked: storage.RecoveryBlocked,
			}
			if storage.GetLastConclusiveObservedAt().IsValid() {
				at := storage.LastConclusiveObservedAt.AsTime()
				item.Storage.LastConclusiveObservedAt = &at
			}
		} else {
			return devicehealthsnapshotentity.Snapshot{}, fmt.Errorf("invalid device storage observation in snapshot")
		}
	}
	if in.GetLastSignalAt().IsValid() {
		observed := in.GetLastSignalAt().AsTime()
		item.LastSignalAt = &observed
	}
	if !item.IsValid() {
		return devicehealthsnapshotentity.Snapshot{}, fmt.Errorf("invalid device health snapshot in response")
	}
	return item, nil
}

var _ devicehealthsnapshotrepo.Repository = (*Repository)(nil)
