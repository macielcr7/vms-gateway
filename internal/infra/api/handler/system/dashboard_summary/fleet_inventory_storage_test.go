package dashboardsummary

import (
	"testing"
	"time"

	devicehealthsnapshot "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_snapshot"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func TestToOpenAPIDeviceStorage(t *testing.T) {
	at := time.Date(2026, 12, 14, 12, 30, 0, 0, time.UTC)
	got := toOpenAPIDeviceStorage(&devicehealthsnapshot.DeviceStorage{
		State: devicehealthsnapshot.StorageDegraded, DiskCount: 4, FailedDisks: 1, ObservedAt: at,
	})
	if got == nil || got.State != openapi.DeviceStorageStateDegraded || got.DiskCount != 4 || got.FailedDisks != 1 || !got.ObservedAt.Equal(at) {
		t.Fatalf("unexpected OpenAPI storage mapping: %+v", got)
	}
	if toOpenAPIDeviceStorage(nil) != nil {
		t.Fatal("nil storage should be omitted")
	}
}
