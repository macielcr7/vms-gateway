package system

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	snapshotentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_snapshot"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	fleetrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/fleet_inventory"
)

type inventoryBatchStub struct {
	calls []fleetrepo.Filter
	size  uint64
	err   error
}

func (s *inventoryBatchStub) ListFleetInventory(_ context.Context, _ requestcontext.RequestContext, f fleetrepo.Filter) ([]fleetrepo.Item, uint64, error) {
	s.calls = append(s.calls, f)
	if s.err != nil {
		return nil, 0, s.err
	}
	var items []fleetrepo.Item
	for i := max(f.AfterID, f.Offset) + 1; i <= s.size && len(items) < int(f.Limit); i++ {
		flag := true
		channel := uint32(i)
		dvr := uint64(17)
		catalog := snapshotentity.Snapshot{ResourceType: f.DeviceType, ResourceID: i, Name: fmt.Sprintf("device,%d", i), Status: "offline", Source: "catalog", ConnectivityAlertOpen: &flag}
		if f.DeviceType == "camera" {
			catalog.DvrID = &dvr
			catalog.Channel = &channel
			catalog.VideoDegradationOpen = &flag
		}
		items = append(items, fleetrepo.Item{Catalog: catalog})
	}
	if f.SkipTotal {
		return items, 0, nil
	}
	return items, s.size, nil
}

func TestFleetInventoryBatchFiltersAndAttention(t *testing.T) {
	stub := &inventoryBatchStub{size: 1000}
	u := Usecase{FleetInventory: stub}
	result, err := u.ListFleetInventory(t.Context(), requestcontext.RequestContext{}, FleetInventoryFilter{
		DeviceType: FleetInventoryDeviceTypeCamera, Query: " test ", LastAlertState: " OPEN ", LastAlertSeverity: "HIGH", WithAlert: true,
		Pagination: pagination.Pagination{Page: 3, PerPage: 20},
	})
	if err != nil || len(stub.calls) != 1 || len(result.Items) != 20 || result.Meta.Total != 1000 {
		t.Fatalf("result=%v calls=%v err=%v", result.Meta, stub.calls, err)
	}
	req := stub.calls[0]
	if req.Offset != 40 || req.Limit != 20 || req.Query != "test" || req.LastAlertState != "open" || req.LastAlertSeverity != "high" || !req.WithAlert {
		t.Fatalf("request=%+v", req)
	}
	first := result.Items[0]
	if first.ID != 41 || !*first.LatestSnapshot.ConnectivityAlertOpen || !*first.LatestSnapshot.VideoDegradationOpen {
		t.Fatalf("catalog fallback=%+v", first)
	}
	dashboard, err := u.ListFleetAttention(t.Context(), requestcontext.RequestContext{}, 5)
	if err != nil || len(stub.calls) != 3 || len(dashboard.Dvrs) != 5 || len(dashboard.Cameras) != 5 || dashboard.Cameras[0].DvrID != 17 {
		t.Fatalf("dashboard calls=%v err=%v", stub.calls, err)
	}
	for _, f := range stub.calls[1:] {
		if !f.AttentionOnly || !f.OfflineFirst || !f.SkipTotal || f.Limit != 5 {
			t.Fatalf("attention filter=%+v", f)
		}
	}
}

func TestFleetInventoryLegacyOnlyWhenUnsupported(t *testing.T) {
	stub := &inventoryBatchStub{err: interfaces.ErrUnavailable}
	u := Usecase{FleetInventory: stub, Alerts: &fakeAlertRepo{},
		Dvrs:    fleetDvrRepoStub{byStatus: map[dvrentity.DvrStatus][]dvrentity.Dvr{dvrentity.DvrStatusUnspecified: {{ID: 10, Name: "legacy", Status: dvrentity.DvrStatusActive}}}},
		Cameras: fleetCameraRepoStub{byStatus: map[cameraentity.CameraStatus][]cameraentity.Camera{}},
	}
	if _, err := u.ListFleetInventory(t.Context(), requestcontext.RequestContext{}, FleetInventoryFilter{}); !errors.Is(err, interfaces.ErrUnavailable) {
		t.Fatalf("server failure masked: %v", err)
	}
	stub.err = fleetrepo.ErrUnsupported
	old, err := u.ListFleetInventory(t.Context(), requestcontext.RequestContext{}, FleetInventoryFilter{})
	if err != nil || len(old.Items) != 1 || old.Items[0].ID != 10 {
		t.Fatalf("legacy fallback=%+v err=%v", old, err)
	}
}

func TestFleetInventoryCSVBatchCost(t *testing.T) {
	for _, size := range []uint64{20, 100, 1000} {
		stub := &inventoryBatchStub{size: size}
		u := Usecase{FleetInventory: stub}
		var dst bytes.Buffer
		err := u.WriteFleetInventoryCSV(t.Context(), requestcontext.RequestContext{}, FleetInventoryFilter{DeviceType: FleetInventoryDeviceTypeCamera, LastAlertState: "open"}, &dst)
		if err != nil || uint64(len(stub.calls)) != (size+99)/100 {
			t.Fatalf("size=%d calls=%v err=%v", size, stub.calls, err)
		}
		for i, f := range stub.calls {
			if f.Limit != 100 || f.AfterID != uint64(i)*100 || f.Offset != 0 || f.SkipTotal != (i > 0) || f.LastAlertState != "open" {
				t.Fatalf("invalid cursor %d: %+v", i, f)
			}
		}
		rows, err := csv.NewReader(&dst).ReadAll()
		if err != nil || len(rows) != int(size)+1 || len(rows[0]) != 18 {
			t.Fatalf("rows=%d err=%v", len(rows), err)
		}
		for i, row := range rows[1:] {
			if row[1] != strconv.Itoa(i+1) || row[2] != "device,"+row[1] {
				t.Fatalf("wrong order or escaped value row %d: %v", i, row)
			}
		}
		t.Logf("devices=%d RPCs=%d", size, len(stub.calls))
	}
}

type fleetWriterFunc func([]byte) (int, error)

func (w fleetWriterFunc) Write(p []byte) (int, error) { return w(p) }

func TestFleetCSVStopsOnCancellationOrWriteFailure(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		stub := &inventoryBatchStub{size: 1000}
		u := Usecase{FleetInventory: stub}
		writer := fleetWriterFunc(func(data []byte) (int, error) {
			if cancelled {
				cancel()
				return len(data), nil
			}
			return 0, io.ErrClosedPipe
		})
		err := u.WriteFleetInventoryCSV(ctx, requestcontext.RequestContext{}, FleetInventoryFilter{}, writer)
		cancel()
		want := io.ErrClosedPipe
		if cancelled {
			want = context.Canceled
		}
		if !errors.Is(err, want) || len(stub.calls) != 1 {
			t.Fatalf("err=%v calls=%d", err, len(stub.calls))
		}
	}
	stub := &inventoryBatchStub{err: interfaces.ErrUnavailable}
	var dst bytes.Buffer
	err := (Usecase{FleetInventory: stub}).WriteFleetInventoryCSV(t.Context(), requestcontext.RequestContext{}, FleetInventoryFilter{}, &dst)
	if !errors.Is(err, interfaces.ErrUnavailable) || dst.Len() != 0 {
		t.Fatalf("premature header: bytes=%d err=%v", dst.Len(), err)
	}
}
