package system

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	devicehealthsnapshotentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_snapshot"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
)

func TestUsecase_ListFleetInventory_RequiresDependencies(t *testing.T) {
	_, err := (Usecase{}).ListFleetInventory(context.Background(), requestcontext.RequestContext{}, FleetInventoryFilter{})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestUsecase_ListFleetInventory_DefaultsToDvrs(t *testing.T) {
	now := time.Date(2026, time.March, 31, 15, 10, 0, 0, time.UTC)
	uc := Usecase{
		Dvrs: fleetDvrRepoStub{
			byStatus: map[dvrentity.DvrStatus][]dvrentity.Dvr{
				dvrentity.DvrStatusUnspecified: {
					{ID: 10, Name: "DVR A", Status: dvrentity.DvrStatusOffline, Manufacturer: "dahua", UpdatedAt: now},
				},
			},
		},
		Cameras: fleetCameraRepoStub{byStatus: map[cameraentity.CameraStatus][]cameraentity.Camera{}},
		Alerts:  &fakeAlertRepo{},
	}

	out, err := uc.ListFleetInventory(context.Background(), requestcontext.RequestContext{}, FleetInventoryFilter{
		Pagination: pagination.Pagination{Page: 1, PerPage: 10},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out.Items) != 1 {
		t.Fatalf("len(out.Items)=%d", len(out.Items))
	}
	if out.Items[0].DeviceType != FleetInventoryDeviceTypeDvr {
		t.Fatalf("device_type=%q", out.Items[0].DeviceType)
	}
	if out.Meta.Total != 1 {
		t.Fatalf("meta.total=%d", out.Meta.Total)
	}
}

func TestUsecase_ListFleetInventory_ListsCamerasWithLastAlert(t *testing.T) {
	now := time.Date(2026, time.March, 31, 15, 12, 0, 0, time.UTC)
	alerts := &fakeAlertRepo{
		listFn: func(_ context.Context, _ requestcontext.RequestContext, filter alertrepo.ListFilter) ([]alertentity.Alert, error) {
			if filter.ResourceType == nil || filter.ResourceID == nil {
				t.Fatalf("expected resource filter, got %+v", filter)
			}
			if *filter.ResourceType == "camera" && *filter.ResourceID == 21 {
				return []alertentity.Alert{{
					ID:        601,
					AlertType: "CAMERA_OFFLINE",
					Severity:  alertentity.SeverityCritical,
					Title:     "Camera offline",
					Message:   "sem frames recentes",
					Source:    "vms-engine",
					UpdatedAt: now.Add(-time.Minute),
				}}, nil
			}
			return nil, nil
		},
	}

	uc := Usecase{
		Dvrs: fleetDvrRepoStub{byStatus: map[dvrentity.DvrStatus][]dvrentity.Dvr{}},
		Cameras: fleetCameraRepoStub{
			byStatus: map[cameraentity.CameraStatus][]cameraentity.Camera{
				cameraentity.CameraStatusOffline: {
					{ID: 21, DvrID: 10, Channel: 3, Name: "Cam Norte", Status: cameraentity.CameraStatusOffline, Model: "IPC", UpdatedAt: now},
				},
			},
		},
		Alerts: alerts,
	}

	out, err := uc.ListFleetInventory(context.Background(), requestcontext.RequestContext{}, FleetInventoryFilter{
		DeviceType: FleetInventoryDeviceTypeCamera,
		Status:     "offline",
		Pagination: pagination.Pagination{Page: 1, PerPage: 10},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out.Items) != 1 {
		t.Fatalf("len(out.Items)=%d", len(out.Items))
	}
	item := out.Items[0]
	if item.DeviceType != FleetInventoryDeviceTypeCamera {
		t.Fatalf("device_type=%q", item.DeviceType)
	}
	if item.DvrID == nil || *item.DvrID != 10 {
		t.Fatalf("dvr_id=%v", item.DvrID)
	}
	if item.Channel == nil || *item.Channel != 3 {
		t.Fatalf("channel=%v", item.Channel)
	}
	if item.LastAlert == nil || item.LastAlert.ID != 601 {
		t.Fatalf("last_alert=%+v", item.LastAlert)
	}
}

func TestUsecase_ListFleetInventory_RejectsInvalidStatus(t *testing.T) {
	uc := Usecase{
		Dvrs:    fleetDvrRepoStub{byStatus: map[dvrentity.DvrStatus][]dvrentity.Dvr{}},
		Cameras: fleetCameraRepoStub{byStatus: map[cameraentity.CameraStatus][]cameraentity.Camera{}},
		Alerts:  &fakeAlertRepo{},
	}

	_, err := uc.ListFleetInventory(context.Background(), requestcontext.RequestContext{}, FleetInventoryFilter{
		DeviceType: FleetInventoryDeviceTypeDvr,
		Status:     "broken",
	})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestUsecase_ListFleetInventory_PropagatesQueryToCatalogPagination(t *testing.T) {
	var seenQuery string
	uc := Usecase{
		Dvrs: fleetDvrRepoStub{
			byStatus: map[dvrentity.DvrStatus][]dvrentity.Dvr{
				dvrentity.DvrStatusUnspecified: {},
			},
			onList: func(p pagination.Pagination, _ dvrentity.DvrStatus) {
				seenQuery = p.Query
			},
		},
		Cameras: fleetCameraRepoStub{byStatus: map[cameraentity.CameraStatus][]cameraentity.Camera{}},
		Alerts:  &fakeAlertRepo{},
	}

	_, err := uc.ListFleetInventory(context.Background(), requestcontext.RequestContext{}, FleetInventoryFilter{
		DeviceType: FleetInventoryDeviceTypeDvr,
		Query:      "  Portaria Norte  ",
		Pagination: pagination.Pagination{Page: 1, PerPage: 10},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if seenQuery != "Portaria Norte" {
		t.Fatalf("query=%q want %q", seenQuery, "Portaria Norte")
	}
}

func TestUsecase_ListFleetInventory_AttentionOnlyCombinesErrorAndOfflineWithPagination(t *testing.T) {
	uc := Usecase{
		Dvrs: fleetDvrRepoStub{
			byStatus: map[dvrentity.DvrStatus][]dvrentity.Dvr{
				dvrentity.DvrStatusError: {
					{ID: 11, Name: "DVR Erro", Status: dvrentity.DvrStatusError},
				},
				dvrentity.DvrStatusOffline: {
					{ID: 10, Name: "DVR Offline", Status: dvrentity.DvrStatusOffline},
				},
			},
		},
		Cameras: fleetCameraRepoStub{byStatus: map[cameraentity.CameraStatus][]cameraentity.Camera{}},
		Alerts:  &fakeAlertRepo{},
	}

	out, err := uc.ListFleetInventory(context.Background(), requestcontext.RequestContext{}, FleetInventoryFilter{
		DeviceType:    FleetInventoryDeviceTypeDvr,
		AttentionOnly: true,
		Pagination:    pagination.Pagination{Page: 2, PerPage: 1},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Meta.Total != 2 {
		t.Fatalf("meta.total=%d want 2", out.Meta.Total)
	}
	if len(out.Items) != 1 {
		t.Fatalf("len(out.Items)=%d want 1", len(out.Items))
	}
	if out.Items[0].ID != 10 || out.Items[0].Status != "offline" {
		t.Fatalf("item=%+v", out.Items[0])
	}
}

func TestUsecase_ListFleetInventory_FiltersByLastAlertSeverity(t *testing.T) {
	now := time.Date(2026, time.March, 31, 16, 0, 0, 0, time.UTC)
	alerts := &fakeAlertRepo{
		listFn: func(_ context.Context, _ requestcontext.RequestContext, filter alertrepo.ListFilter) ([]alertentity.Alert, error) {
			if filter.ResourceType == nil || filter.ResourceID == nil {
				return nil, nil
			}
			switch *filter.ResourceID {
			case 10:
				return []alertentity.Alert{{
					ID:        700,
					AlertType: "DVR_OFFLINE",
					Severity:  alertentity.SeverityHigh,
					Title:     "DVR offline",
					Source:    "vms-engine",
					UpdatedAt: now.Add(-2 * time.Minute),
				}}, nil
			case 11:
				return []alertentity.Alert{{
					ID:        701,
					AlertType: "DVR_ERROR",
					Severity:  alertentity.SeverityCritical,
					Title:     "DVR em erro",
					Source:    "vms-engine",
					UpdatedAt: now.Add(-time.Minute),
				}}, nil
			default:
				return nil, nil
			}
		},
	}

	uc := Usecase{
		Dvrs: fleetDvrRepoStub{
			byStatus: map[dvrentity.DvrStatus][]dvrentity.Dvr{
				dvrentity.DvrStatusUnspecified: {
					{ID: 10, Name: "DVR Norte", Status: dvrentity.DvrStatusOffline, UpdatedAt: now},
					{ID: 11, Name: "DVR Sul", Status: dvrentity.DvrStatusError, UpdatedAt: now},
				},
			},
		},
		Cameras: fleetCameraRepoStub{byStatus: map[cameraentity.CameraStatus][]cameraentity.Camera{}},
		Alerts:  alerts,
	}

	out, err := uc.ListFleetInventory(context.Background(), requestcontext.RequestContext{}, FleetInventoryFilter{
		DeviceType:        FleetInventoryDeviceTypeDvr,
		LastAlertSeverity: "critical",
		Pagination:        pagination.Pagination{Page: 1, PerPage: 10},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Meta.Total != 1 {
		t.Fatalf("meta.total=%d want 1", out.Meta.Total)
	}
	if len(out.Items) != 1 {
		t.Fatalf("len(out.Items)=%d want 1", len(out.Items))
	}
	if out.Items[0].ID != 11 {
		t.Fatalf("item=%+v", out.Items[0])
	}
}

func TestUsecase_ListFleetInventory_WithAlertOnlySkipsDevicesWithoutAlert(t *testing.T) {
	now := time.Date(2026, time.March, 31, 16, 5, 0, 0, time.UTC)
	alerts := &fakeAlertRepo{
		listFn: func(_ context.Context, _ requestcontext.RequestContext, filter alertrepo.ListFilter) ([]alertentity.Alert, error) {
			if filter.ResourceType == nil || filter.ResourceID == nil {
				return nil, nil
			}
			if *filter.ResourceType == "camera" && *filter.ResourceID == 21 {
				return []alertentity.Alert{{
					ID:        800,
					AlertType: "CAMERA_OFFLINE",
					Severity:  alertentity.SeverityHigh,
					Title:     "Camera offline",
					Source:    "vms-engine",
					UpdatedAt: now.Add(-time.Minute),
				}}, nil
			}
			return nil, nil
		},
	}

	uc := Usecase{
		Dvrs: fleetDvrRepoStub{byStatus: map[dvrentity.DvrStatus][]dvrentity.Dvr{}},
		Cameras: fleetCameraRepoStub{
			byStatus: map[cameraentity.CameraStatus][]cameraentity.Camera{
				cameraentity.CameraStatusUnspecified: {
					{ID: 21, DvrID: 10, Channel: 1, Name: "Cam Norte", Status: cameraentity.CameraStatusOffline, UpdatedAt: now},
					{ID: 22, DvrID: 10, Channel: 2, Name: "Cam Sul", Status: cameraentity.CameraStatusActive, UpdatedAt: now},
				},
			},
		},
		Alerts: alerts,
	}

	out, err := uc.ListFleetInventory(context.Background(), requestcontext.RequestContext{}, FleetInventoryFilter{
		DeviceType: FleetInventoryDeviceTypeCamera,
		WithAlert:  true,
		Pagination: pagination.Pagination{Page: 1, PerPage: 10},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Meta.Total != 1 {
		t.Fatalf("meta.total=%d want 1", out.Meta.Total)
	}
	if len(out.Items) != 1 {
		t.Fatalf("len(out.Items)=%d want 1", len(out.Items))
	}
	if out.Items[0].ID != 21 {
		t.Fatalf("item=%+v", out.Items[0])
	}
	if out.Items[0].LastAlert == nil || out.Items[0].LastAlert.ID != 800 {
		t.Fatalf("last_alert=%+v", out.Items[0].LastAlert)
	}
}

func TestUsecase_ListFleetInventory_FiltersByLastAlertState(t *testing.T) {
	now := time.Date(2026, time.March, 31, 16, 10, 0, 0, time.UTC)
	alerts := &fakeAlertRepo{
		listFn: func(_ context.Context, _ requestcontext.RequestContext, filter alertrepo.ListFilter) ([]alertentity.Alert, error) {
			if filter.ResourceType == nil || filter.ResourceID == nil {
				return nil, nil
			}
			switch *filter.ResourceID {
			case 21:
				return []alertentity.Alert{{
					ID:           810,
					AlertType:    "CAMERA_ERROR",
					Severity:     alertentity.SeverityHigh,
					Title:        "Camera reconhecida",
					Source:       "vms-engine",
					Acknowledged: true,
					Resolved:     false,
					UpdatedAt:    now.Add(-2 * time.Minute),
				}}, nil
			case 22:
				return []alertentity.Alert{{
					ID:           811,
					AlertType:    "CAMERA_OFFLINE",
					Severity:     alertentity.SeverityCritical,
					Title:        "Camera resolvida",
					Source:       "vms-engine",
					Acknowledged: true,
					Resolved:     true,
					UpdatedAt:    now.Add(-time.Minute),
				}}, nil
			default:
				return nil, nil
			}
		},
	}

	uc := Usecase{
		Dvrs: fleetDvrRepoStub{byStatus: map[dvrentity.DvrStatus][]dvrentity.Dvr{}},
		Cameras: fleetCameraRepoStub{
			byStatus: map[cameraentity.CameraStatus][]cameraentity.Camera{
				cameraentity.CameraStatusUnspecified: {
					{ID: 21, DvrID: 10, Channel: 1, Name: "Cam Reconhecida", Status: cameraentity.CameraStatusError, UpdatedAt: now},
					{ID: 22, DvrID: 10, Channel: 2, Name: "Cam Resolvida", Status: cameraentity.CameraStatusOffline, UpdatedAt: now},
				},
			},
		},
		Alerts: alerts,
	}

	out, err := uc.ListFleetInventory(context.Background(), requestcontext.RequestContext{}, FleetInventoryFilter{
		DeviceType:     FleetInventoryDeviceTypeCamera,
		LastAlertState: "acknowledged",
		Pagination:     pagination.Pagination{Page: 1, PerPage: 10},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Meta.Total != 1 {
		t.Fatalf("meta.total=%d want 1", out.Meta.Total)
	}
	if len(out.Items) != 1 {
		t.Fatalf("len(out.Items)=%d want 1", len(out.Items))
	}
	if out.Items[0].ID != 21 {
		t.Fatalf("item=%+v", out.Items[0])
	}
}

func TestUsecase_ListFleetInventory_RejectsInvalidLastAlertState(t *testing.T) {
	uc := Usecase{
		Dvrs:    fleetDvrRepoStub{byStatus: map[dvrentity.DvrStatus][]dvrentity.Dvr{}},
		Cameras: fleetCameraRepoStub{byStatus: map[cameraentity.CameraStatus][]cameraentity.Camera{}},
		Alerts:  &fakeAlertRepo{},
	}

	_, err := uc.ListFleetInventory(context.Background(), requestcontext.RequestContext{}, FleetInventoryFilter{
		DeviceType:     FleetInventoryDeviceTypeDvr,
		LastAlertState: "closed",
	})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestUsecase_ExportFleetInventoryCSV(t *testing.T) {
	now := time.Date(2026, time.March, 31, 15, 20, 0, 0, time.UTC)
	alerts := &fakeAlertRepo{
		listFn: func(_ context.Context, _ requestcontext.RequestContext, filter alertrepo.ListFilter) ([]alertentity.Alert, error) {
			if filter.ResourceType == nil || filter.ResourceID == nil {
				return nil, nil
			}
			if *filter.ResourceType == "dvr" && *filter.ResourceID == 10 {
				return []alertentity.Alert{{
					ID:        700,
					AlertType: "DVR_OFFLINE",
					Severity:  alertentity.SeverityHigh,
					Title:     "DVR offline",
					Source:    "vms-engine",
					UpdatedAt: now.Add(-time.Minute),
				}}, nil
			}
			return nil, nil
		},
	}

	uc := Usecase{
		Dvrs: fleetDvrRepoStub{
			byStatus: map[dvrentity.DvrStatus][]dvrentity.Dvr{
				dvrentity.DvrStatusUnspecified: {
					{ID: 10, Name: "DVR A", Status: dvrentity.DvrStatusOffline, Manufacturer: "hikvision", Model: "DS", SerialNumber: "SN-10", UpdatedAt: now},
				},
			},
		},
		Cameras: fleetCameraRepoStub{byStatus: map[cameraentity.CameraStatus][]cameraentity.Camera{}},
		Alerts:  alerts,
	}

	payload, err := uc.ExportFleetInventoryCSV(context.Background(), requestcontext.RequestContext{}, FleetInventoryFilter{
		DeviceType: FleetInventoryDeviceTypeDvr,
	})
	if err != nil {
		t.Fatalf("ExportFleetInventoryCSV error: %v", err)
	}

	got := string(payload)
	if !strings.Contains(got, "device_type,id,name,status") {
		t.Fatalf("missing csv header: %q", got)
	}
	if !strings.Contains(got, "dvr,10,DVR A,offline") {
		t.Fatalf("missing item row: %q", got)
	}
	if !strings.Contains(got, "DVR_OFFLINE,high,DVR offline,vms-engine") {
		t.Fatalf("missing alert columns: %q", got)
	}
}

func TestUsecase_ListFleetInventory_MaterializesLatestSnapshot(t *testing.T) {
	now := time.Date(2026, time.April, 1, 12, 0, 0, 0, time.UTC)
	snapshots := &fakeDeviceHealthSnapshotRepo{
		lastItems: []devicehealthsnapshotentity.Snapshot{
			{
				ResourceType:    "dvr",
				ResourceID:      10,
				Name:            "DVR A",
				Status:          "offline",
				Source:          devicehealthsnapshotentity.SourceCatalog,
				FirmwareVersion: stringPtr("V4.0.0"),
				CapturedAt:      now,
			},
		},
	}
	uc := Usecase{
		Dvrs: fleetDvrRepoStub{
			byStatus: map[dvrentity.DvrStatus][]dvrentity.Dvr{
				dvrentity.DvrStatusUnspecified: {
					{ID: 10, Name: "DVR A", Status: dvrentity.DvrStatusOffline, Manufacturer: "hikvision", Model: "DS", FirmwareVersion: "V4.0.0", SerialNumber: "SN-10", UpdatedAt: now},
				},
			},
		},
		Cameras:               fleetCameraRepoStub{byStatus: map[cameraentity.CameraStatus][]cameraentity.Camera{}},
		Alerts:                &fakeAlertRepo{},
		DeviceHealthSnapshots: snapshots,
	}

	out, err := uc.ListFleetInventory(context.Background(), requestcontext.RequestContext{}, FleetInventoryFilter{
		Pagination: pagination.Pagination{Page: 1, PerPage: 10},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snapshots.lastRefs) != 1 {
		t.Fatalf("snapshot refs=%d", len(snapshots.lastRefs))
	}
	if snapshots.lastRefs[0].ResourceType != "dvr" || snapshots.lastRefs[0].ResourceID != 10 {
		t.Fatalf("refs=%+v", snapshots.lastRefs)
	}
	if len(out.Items) != 1 || out.Items[0].LatestSnapshot == nil {
		t.Fatalf("latest_snapshot=%+v", out.Items)
	}
	if got := out.Items[0].LatestSnapshot.FirmwareVersion; got == nil || *got != "V4.0.0" {
		t.Fatalf("firmware=%v", got)
	}
}

type fakeDeviceHealthSnapshotRepo struct {
	lastRefs  []devicehealthsnapshotentity.Ref
	lastItems []devicehealthsnapshotentity.Snapshot
}

func (f *fakeDeviceHealthSnapshotRepo) GetDeviceHealthSnapshots(_ context.Context, _ requestcontext.RequestContext, refs []devicehealthsnapshotentity.Ref) ([]devicehealthsnapshotentity.Snapshot, error) {
	f.lastRefs = append([]devicehealthsnapshotentity.Ref(nil), refs...)
	return f.lastItems, nil
}

func (f *fakeDeviceHealthSnapshotRepo) UpsertDeviceHealthSnapshots(_ context.Context, _ requestcontext.RequestContext, items []devicehealthsnapshotentity.Snapshot) ([]devicehealthsnapshotentity.Snapshot, error) {
	f.lastItems = append([]devicehealthsnapshotentity.Snapshot(nil), items...)
	return items, nil
}

func stringPtr(value string) *string {
	return &value
}
