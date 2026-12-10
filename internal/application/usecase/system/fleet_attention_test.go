package system

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
)

type fleetDvrRepoStub struct {
	byStatus map[dvrentity.DvrStatus][]dvrentity.Dvr
	onCount  func(string, string) uint64
	onList   func(pagination.Pagination, dvrentity.DvrStatus)
}

func (s fleetDvrRepoStub) CountDvrs(_ context.Context, _ requestcontext.RequestContext, status, _ string, query string) (uint64, error) {
	if s.onCount != nil {
		return s.onCount(status, query), nil
	}
	return uint64(len(s.byStatus[dvrentity.DvrStatus(status)])), nil
}

func (s fleetDvrRepoStub) ListDvrs(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, status dvrentity.DvrStatus, _ string) ([]dvrentity.Dvr, pagination.Meta, error) {
	if s.onList != nil {
		s.onList(p, status)
	}
	items := s.byStatus[status]
	limit := int(p.PerPage)
	if limit <= 0 || limit > len(items) {
		limit = len(items)
	}
	return items[:limit], pagination.Meta{Page: 1, PerPage: p.PerPage, Total: uint64(len(items))}, nil
}

type fleetCameraRepoStub struct {
	byStatus map[cameraentity.CameraStatus][]cameraentity.Camera
	onCount  func(string, string) uint64
	onList   func(pagination.Pagination, cameraentity.CameraStatus)
}

func (s fleetCameraRepoStub) CountCameras(_ context.Context, _ requestcontext.RequestContext, _ uint64, status string, _ *uint32, query string) (uint64, error) {
	if s.onCount != nil {
		return s.onCount(status, query), nil
	}
	return uint64(len(s.byStatus[cameraentity.CameraStatus(status)])), nil
}

func (s fleetCameraRepoStub) ListCameras(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, _ uint64, status cameraentity.CameraStatus, _ uint32) ([]cameraentity.Camera, pagination.Meta, error) {
	if s.onList != nil {
		s.onList(p, status)
	}
	items := s.byStatus[status]
	limit := int(p.PerPage)
	if limit <= 0 || limit > len(items) {
		limit = len(items)
	}
	return items[:limit], pagination.Meta{Page: 1, PerPage: p.PerPage, Total: uint64(len(items))}, nil
}

func TestUsecase_ListFleetAttention_RequiresDependencies(t *testing.T) {
	_, err := (Usecase{}).ListFleetAttention(context.Background(), requestcontext.RequestContext{}, 5)
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestUsecase_ListFleetAttention_ReturnsDevicesWithLatestAlert(t *testing.T) {
	now := time.Date(2026, time.March, 31, 15, 0, 0, 0, time.UTC)
	alerts := &fakeAlertRepo{
		listFn: func(_ context.Context, _ requestcontext.RequestContext, filter alertrepo.ListFilter) ([]alertentity.Alert, error) {
			if filter.ResourceType == nil || filter.ResourceID == nil {
				t.Fatalf("expected resource filter, got %+v", filter)
			}
			switch *filter.ResourceType {
			case "dvr":
				if *filter.ResourceID == 10 {
					return []alertentity.Alert{{
						ID:        501,
						AlertType: "DVR_OFFLINE",
						Severity:  alertentity.SeverityHigh,
						Title:     "DVR offline",
						Message:   "gravador sem resposta",
						Source:    "vms-engine",
						UpdatedAt: now,
					}}, nil
				}
			case "camera":
				if *filter.ResourceID == 21 {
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
			}
			return nil, nil
		},
	}

	uc := Usecase{
		Dvrs: fleetDvrRepoStub{
			byStatus: map[dvrentity.DvrStatus][]dvrentity.Dvr{
				dvrentity.DvrStatusOffline: {
					{ID: 10, Name: "DVR A", Status: dvrentity.DvrStatusOffline, Manufacturer: "dahua", Model: "XVR", SerialNumber: "SN-10"},
				},
				dvrentity.DvrStatusError: {
					{ID: 11, Name: "DVR B", Status: dvrentity.DvrStatusError, Manufacturer: "hikvision", Model: "DS", SerialNumber: "SN-11"},
				},
			},
		},
		Cameras: fleetCameraRepoStub{
			byStatus: map[cameraentity.CameraStatus][]cameraentity.Camera{
				cameraentity.CameraStatusOffline: {
					{ID: 21, DvrID: 10, Channel: 3, Name: "Cam Norte", Status: cameraentity.CameraStatusOffline, Model: "IPC"},
				},
				cameraentity.CameraStatusError: {
					{ID: 22, DvrID: 11, Channel: 5, Name: "Cam Sul", Status: cameraentity.CameraStatusError, Model: "Bullet"},
				},
			},
		},
		Alerts: alerts,
	}

	out, err := uc.ListFleetAttention(context.Background(), requestcontext.RequestContext{}, 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out.Dvrs) != 2 {
		t.Fatalf("len(out.Dvrs)=%d", len(out.Dvrs))
	}
	if len(out.Cameras) != 2 {
		t.Fatalf("len(out.Cameras)=%d", len(out.Cameras))
	}
	if out.Dvrs[0].ID != 10 || out.Dvrs[0].LastAlert == nil || out.Dvrs[0].LastAlert.ID != 501 {
		t.Fatalf("unexpected first dvr attention item: %+v", out.Dvrs[0])
	}
	if out.Cameras[0].ID != 21 || out.Cameras[0].LastAlert == nil || out.Cameras[0].LastAlert.ID != 601 {
		t.Fatalf("unexpected first camera attention item: %+v", out.Cameras[0])
	}
	if out.Dvrs[1].ID != 11 || out.Dvrs[1].LastAlert != nil {
		t.Fatalf("unexpected second dvr attention item: %+v", out.Dvrs[1])
	}
}
