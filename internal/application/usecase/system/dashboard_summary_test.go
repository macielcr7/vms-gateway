package system

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
)

type dvrCounterStub struct {
	total    uint64
	byStatus map[string]uint64
}

func (s dvrCounterStub) CountDvrs(_ context.Context, _ requestcontext.RequestContext, status, _, _ string) (uint64, error) {
	if status == "" {
		return s.total, nil
	}
	return s.byStatus[status], nil
}

func (s dvrCounterStub) ListDvrs(context.Context, requestcontext.RequestContext, pagination.Pagination, dvrentity.DvrStatus, string) ([]dvrentity.Dvr, pagination.Meta, error) {
	panic("not used")
}

type cameraCounterStub struct {
	total    uint64
	byStatus map[string]uint64
}

func (s cameraCounterStub) CountCameras(_ context.Context, _ requestcontext.RequestContext, _ uint64, status string, _ *uint32, _ string) (uint64, error) {
	if status == "" {
		return s.total, nil
	}
	return s.byStatus[status], nil
}

func (s cameraCounterStub) ListCameras(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, cameraentity.CameraStatus, uint32) ([]cameraentity.Camera, pagination.Meta, error) {
	panic("not used")
}

type activityCounterStub struct{ total uint64 }

func (s activityCounterStub) CountActivityLogs(context.Context, requestcontext.RequestContext, activitylogrepo.ListFilter) (uint64, error) {
	return s.total, nil
}

type alertCounterStub struct {
	total          uint64
	lastResolved   *bool
	lastFilterSeen alertrepo.ListFilter
}

func (s *alertCounterStub) CountAlerts(_ context.Context, _ requestcontext.RequestContext, filter alertrepo.ListFilter) (uint64, error) {
	s.lastFilterSeen = filter
	s.lastResolved = filter.Resolved
	return s.total, nil
}

func TestUsecase_GetDashboardSummary_RequiresCounters(t *testing.T) {
	uc := Usecase{}
	_, err := uc.GetDashboardSummary(context.Background(), requestcontext.RequestContext{})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestUsecase_GetDashboardSummary_CountsWithoutListingRecords(t *testing.T) {
	alerts := &alertCounterStub{total: 4}
	uc := Usecase{
		Dvrs: dvrCounterStub{
			total: 3,
			byStatus: map[string]uint64{
				"active":   1,
				"inactive": 0,
				"error":    1,
				"offline":  1,
			},
		},
		Cameras: cameraCounterStub{
			total: 12,
			byStatus: map[string]uint64{
				"active":   8,
				"inactive": 1,
				"error":    2,
				"offline":  1,
			},
		},
		AlertCounts:  alerts,
		ActivityLogs: activityCounterStub{total: 27},
	}

	out, err := uc.GetDashboardSummary(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if out.DvrsTotal != 3 || out.CamerasTotal != 12 || out.OpenAlerts != 4 || out.AuthEvents != 27 {
		t.Fatalf("unexpected summary: %+v", out)
	}
	if out.DvrsByStatus.Error != 1 || out.DvrsByStatus.Offline != 1 {
		t.Fatalf("unexpected dvr status counts: %+v", out.DvrsByStatus)
	}
	if out.CamerasByStatus.Active != 8 || out.CamerasByStatus.Error != 2 || out.CamerasByStatus.Offline != 1 {
		t.Fatalf("unexpected camera status counts: %+v", out.CamerasByStatus)
	}
	if alerts.lastResolved == nil || *alerts.lastResolved {
		t.Fatalf("expected unresolved alert count filter, got %+v", alerts.lastFilterSeen)
	}
}
