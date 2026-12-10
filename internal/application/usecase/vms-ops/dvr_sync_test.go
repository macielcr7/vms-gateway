package vmsops

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type syncCamerasRepoSpy struct {
	cams        []cameraentity.Camera
	createFn    func(context.Context, requestcontext.RequestContext, cameraentity.Camera) (cameraentity.Camera, error)
	updateFn    func(context.Context, requestcontext.RequestContext, uint64, cameraentity.CameraPatch) (cameraentity.Camera, error)
	listByDvrFn func(context.Context, requestcontext.RequestContext, uint64) ([]cameraentity.Camera, error)
}

func (s syncCamerasRepoSpy) ListCameras(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, cameraentity.CameraStatus, uint32) ([]cameraentity.Camera, pagination.Meta, error) {
	panic("not used")
}

func (s syncCamerasRepoSpy) GetCamera(context.Context, requestcontext.RequestContext, uint64) (cameraentity.Camera, error) {
	panic("not used")
}

func (s syncCamerasRepoSpy) CreateCamera(ctx context.Context, rctx requestcontext.RequestContext, in cameraentity.Camera) (cameraentity.Camera, error) {
	if s.createFn != nil {
		return s.createFn(ctx, rctx, in)
	}
	return in, nil
}

func (s syncCamerasRepoSpy) UpdateCamera(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64, patch cameraentity.CameraPatch) (cameraentity.Camera, error) {
	if s.updateFn != nil {
		return s.updateFn(ctx, rctx, cameraID, patch)
	}
	return cameraentity.Camera{}, nil
}

func (s syncCamerasRepoSpy) DeleteCamera(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("not used")
}

func (s syncCamerasRepoSpy) ListCamerasByDvr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) ([]cameraentity.Camera, error) {
	if s.listByDvrFn != nil {
		return s.listByDvrFn(ctx, rctx, dvrID)
	}
	return s.cams, nil
}

func TestPreviewDvrSync_AllowsHikvision(t *testing.T) {
	engineCalled := false
	u := Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvrentity.Dvr{
			ID:           7,
			IPAddress:    "10.0.0.7",
			Port:         8000,
			Username:     "admin",
			Password:     "secret",
			Manufacturer: dvrentity.ManufacturerHikvision,
			Status:       dvrentity.DvrStatusActive,
		}},
		Cameras:       fakeCamerasRepo{},
		GlobalTimeout: time.Second,
		Engine: liveEngineSpy{
			discoverDvrCatalogFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.DiscoverDvrCatalogInput) (bool, interfaces.DvrCatalogSnapshot, string, error) {
				engineCalled = true
				if in.Dvr.Manufacturer != dvrentity.ManufacturerHikvision {
					t.Fatalf("manufacturer=%q want %q", in.Dvr.Manufacturer, dvrentity.ManufacturerHikvision)
				}
				return true, interfaces.DvrCatalogSnapshot{
					ReportedChannels: 16,
					NamedChannels:    2,
					DeviceTypeSDKEx:  "iDS-7216HQHI-M2/FA",
					SoftwareVersion:  "5.5.0",
					SerialNumber:     "ABC123",
					Cameras: []interfaces.DiscoveredCamera{
						{Channel: 1, Name: "Recepcao", ReadOK: true},
						{Channel: 9, Name: "Entrada", ReadOK: true},
					},
				}, "", nil
			},
		},
	}

	out, err := u.PreviewDvrSync(context.Background(), requestcontext.RequestContext{UserID: 99}, 7)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !engineCalled {
		t.Fatalf("expected engine discovery to be called")
	}
	if out.Summary.DiscoveredChannels != 16 {
		t.Fatalf("discovered_channels=%d want 16", out.Summary.DiscoveredChannels)
	}
	if len(out.Cameras) != 2 {
		t.Fatalf("camera_count=%d want 2", len(out.Cameras))
	}
	if out.Cameras[0].Action != "create" {
		t.Fatalf("action=%q want create", out.Cameras[0].Action)
	}
}

func TestApplyDvrSync_AllowsHikvision(t *testing.T) {
	createCalled := false
	u := Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvrentity.Dvr{
			ID:           8,
			IPAddress:    "10.0.0.8",
			Port:         8000,
			Username:     "admin",
			Password:     "secret",
			Manufacturer: dvrentity.ManufacturerHikvision,
			Status:       dvrentity.DvrStatusActive,
		}},
		Cameras: syncCamerasRepoSpy{
			createFn: func(_ context.Context, _ requestcontext.RequestContext, in cameraentity.Camera) (cameraentity.Camera, error) {
				createCalled = true
				if in.Channel != 3 {
					t.Fatalf("channel=%d want 3", in.Channel)
				}
				if in.Name != "Porta principal" {
					t.Fatalf("name=%q", in.Name)
				}
				if in.StreamType != cameraentity.StreamTypeMain {
					t.Fatalf("stream_type=%q want main", in.StreamType)
				}
				in.ID = 55
				return in, nil
			},
		},
		GlobalTimeout: time.Second,
	}

	out, err := u.ApplyDvrSync(context.Background(), requestcontext.RequestContext{UserID: 99}, DvrSyncApplyInput{
		DvrID: 8,
		Cameras: []DvrSyncApplyCameraInput{{
			Channel:     3,
			Selected:    true,
			Name:        "Porta principal",
			Description: "Canal Hikvision",
			StreamType:  cameraentity.StreamTypeMain,
		}},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !createCalled {
		t.Fatalf("expected create camera to be called")
	}
	if out.Created != 1 {
		t.Fatalf("created=%d want 1", out.Created)
	}
	if len(out.Items) != 1 || out.Items[0].CameraID != 55 {
		t.Fatalf("unexpected items: %+v", out.Items)
	}
}

func TestPreviewDvrSync_MarksUpdateWhenNormalizedFieldsWouldChange(t *testing.T) {
	u := Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvrentity.Dvr{
			ID:           9,
			IPAddress:    "10.0.0.9",
			Port:         37777,
			Username:     "admin",
			Password:     "secret",
			Manufacturer: dvrentity.ManufacturerHikvision,
			Status:       dvrentity.DvrStatusActive,
		}},
		Cameras: syncCamerasRepoSpy{
			cams: []cameraentity.Camera{{
				ID:          70,
				DvrID:       9,
				Channel:     3,
				Name:        "Porta principal",
				Description: "  Entrada social  ",
				StreamType:  cameraentity.StreamTypeUnspecified,
				Status:      cameraentity.CameraStatusActive,
			}},
		},
		GlobalTimeout: time.Second,
		Engine: liveEngineSpy{
			discoverDvrCatalogFn: func(_ context.Context, _ requestcontext.RequestContext, _ interfaces.DiscoverDvrCatalogInput) (bool, interfaces.DvrCatalogSnapshot, string, error) {
				return true, interfaces.DvrCatalogSnapshot{
					ReportedChannels: 16,
					NamedChannels:    1,
					Cameras: []interfaces.DiscoveredCamera{
						{Channel: 3, Name: "Porta principal", ReadOK: true},
					},
				}, "", nil
			},
		},
	}

	out, err := u.PreviewDvrSync(context.Background(), requestcontext.RequestContext{UserID: 99}, 9)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(out.Cameras) != 1 {
		t.Fatalf("camera_count=%d want 1", len(out.Cameras))
	}
	if out.Cameras[0].Action != "update" {
		t.Fatalf("action=%q want update", out.Cameras[0].Action)
	}
	if !out.Cameras[0].DefaultSelected {
		t.Fatalf("expected update row to be selected by default")
	}
	if out.Cameras[0].SuggestedDescription != "Entrada social" {
		t.Fatalf("suggested_description=%q", out.Cameras[0].SuggestedDescription)
	}
	if out.Cameras[0].SuggestedStreamType != cameraentity.StreamTypeMain {
		t.Fatalf("suggested_stream_type=%q want main", out.Cameras[0].SuggestedStreamType)
	}
	if out.Summary.ToUpdate != 1 {
		t.Fatalf("to_update=%d want 1", out.Summary.ToUpdate)
	}
}
