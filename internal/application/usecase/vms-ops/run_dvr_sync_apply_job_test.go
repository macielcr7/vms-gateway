package vmsops

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type dvrSyncApplyBatchCamerasRepoSpy struct {
	items       []cameraentity.Camera
	createCalls []cameraentity.Camera
	createErr   error
}

func (s *dvrSyncApplyBatchCamerasRepoSpy) ListCameras(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, cameraentity.CameraStatus, uint32) ([]cameraentity.Camera, pagination.Meta, error) {
	panic("not used")
}

func (s *dvrSyncApplyBatchCamerasRepoSpy) GetCamera(_ context.Context, _ requestcontext.RequestContext, cameraID uint64) (cameraentity.Camera, error) {
	for _, item := range s.items {
		if item.ID == cameraID {
			return item, nil
		}
	}
	return cameraentity.Camera{}, errors.New("not found")
}

func (s *dvrSyncApplyBatchCamerasRepoSpy) CreateCamera(_ context.Context, _ requestcontext.RequestContext, item cameraentity.Camera) (cameraentity.Camera, error) {
	if s.createErr != nil {
		return cameraentity.Camera{}, s.createErr
	}
	item.ID = uint64(1000 + len(s.createCalls) + 1)
	s.createCalls = append(s.createCalls, item)
	s.items = append(s.items, item)
	return item, nil
}

func (s *dvrSyncApplyBatchCamerasRepoSpy) UpdateCamera(context.Context, requestcontext.RequestContext, uint64, cameraentity.CameraPatch) (cameraentity.Camera, error) {
	panic("not used")
}

func (s *dvrSyncApplyBatchCamerasRepoSpy) DeleteCamera(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("not used")
}

func (s *dvrSyncApplyBatchCamerasRepoSpy) ListCamerasByDvr(_ context.Context, _ requestcontext.RequestContext, dvrID uint64) ([]cameraentity.Camera, error) {
	out := make([]cameraentity.Camera, 0, len(s.items))
	for _, item := range s.items {
		if item.DvrID == dvrID {
			out = append(out, item)
		}
	}
	return out, nil
}

func TestRunDvrSyncApplyBatchJob_CompletesAndSkipsCleanDvrs(t *testing.T) {
	now := time.Date(2026, 4, 1, 19, 0, 0, 0, time.UTC)
	jobRepo := &bulkOperationJobRepoSpy{}
	cameraRepo := &dvrSyncApplyBatchCamerasRepoSpy{
		items: []cameraentity.Camera{
			{
				ID:          201,
				DvrID:       8,
				Channel:     1,
				Name:        "Cam Sul",
				Description: "Canal 1",
				StreamType:  cameraentity.StreamTypeMain,
				Status:      cameraentity.CameraStatusActive,
			},
		},
	}

	u := Usecase{
		Dvrs: dvrSyncPreviewBatchDvrsRepoSpy{items: map[uint64]dvrentity.Dvr{
			7: {
				ID:           7,
				IPAddress:    "10.0.0.7",
				Port:         8000,
				Username:     "admin",
				Password:     "secret",
				Manufacturer: dvrentity.ManufacturerHikvision,
				Status:       dvrentity.DvrStatusActive,
			},
			8: {
				ID:              8,
				IPAddress:       "10.0.0.8",
				Port:            8000,
				Username:        "admin",
				Password:        "secret",
				Manufacturer:    dvrentity.ManufacturerHikvision,
				FirmwareVersion: "V4.0.1",
				SerialNumber:    "SN-8",
				MaxChannels:     4,
				Status:          dvrentity.DvrStatusActive,
			},
		}},
		Cameras:           cameraRepo,
		BulkOperationJobs: jobRepo,
		GlobalTimeout:     time.Second,
		Now: func() time.Time {
			return now
		},
		Engine: liveEngineSpy{
			discoverDvrCatalogFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.DiscoverDvrCatalogInput) (bool, interfaces.DvrCatalogSnapshot, string, error) {
				if in.Dvr.ID == 7 {
					return true, interfaces.DvrCatalogSnapshot{
						ReportedChannels: 8,
						NamedChannels:    1,
						SoftwareVersion:  "V4.0.1",
						SerialNumber:     "SN-7",
						Cameras: []interfaces.DiscoveredCamera{
							{Channel: 1, Name: "Cam Norte", ReadOK: true},
						},
					}, "", nil
				}
				return true, interfaces.DvrCatalogSnapshot{
					ReportedChannels: 4,
					NamedChannels:    1,
					SoftwareVersion:  "V4.0.1",
					SerialNumber:     "SN-8",
					Cameras: []interfaces.DiscoveredCamera{
						{Channel: 1, Name: "Cam Sul", ReadOK: true},
					},
				}, "", nil
			},
		},
	}

	result, err := u.RunDvrSyncApplyBatchJob(context.Background(), requestcontext.RequestContext{UserID: 77}, DvrSyncApplyBatchJobParams{
		DvrIDs: []uint64{7, 8},
	})
	if err != nil {
		t.Fatalf("RunDvrSyncApplyBatchJob error: %v", err)
	}

	if result.Job.Status != "completed" || result.Job.SucceededItems != 1 || result.Job.FailedItems != 0 || result.Job.ProcessedItems != 2 {
		t.Fatalf("job=%+v", result.Job)
	}
	if len(result.Items) != 2 {
		t.Fatalf("items=%d", len(result.Items))
	}
	if result.Items[0].Status != "applied" {
		t.Fatalf("first item status=%s", result.Items[0].Status)
	}
	if result.Items[0].Result == nil || result.Items[0].Result.Created != 1 {
		t.Fatalf("first item result=%+v", result.Items[0].Result)
	}
	if result.Items[1].Status != "skipped" {
		t.Fatalf("second item status=%s", result.Items[1].Status)
	}
	if len(cameraRepo.createCalls) != 1 {
		t.Fatalf("create calls=%d", len(cameraRepo.createCalls))
	}
	if len(jobRepo.updateItems) != 2 {
		t.Fatalf("update items=%d", len(jobRepo.updateItems))
	}
	if jobRepo.updateItems[1].params.Status != "skipped" {
		t.Fatalf("second item persisted status=%s", jobRepo.updateItems[1].params.Status)
	}
}

func TestRunDvrSyncApplyBatchJob_PartialFailure(t *testing.T) {
	now := time.Date(2026, 4, 1, 19, 10, 0, 0, time.UTC)
	jobRepo := &bulkOperationJobRepoSpy{}
	cameraRepo := &dvrSyncApplyBatchCamerasRepoSpy{
		createErr: errors.New("falha no apply"),
	}

	u := Usecase{
		Dvrs: dvrSyncPreviewBatchDvrsRepoSpy{items: map[uint64]dvrentity.Dvr{
			9: {
				ID:           9,
				IPAddress:    "10.0.0.9",
				Port:         8000,
				Username:     "admin",
				Password:     "secret",
				Manufacturer: dvrentity.ManufacturerHikvision,
				Status:       dvrentity.DvrStatusActive,
			},
			10: {
				ID:           10,
				IPAddress:    "10.0.0.10",
				Port:         37777,
				Username:     "admin",
				Password:     "secret",
				Manufacturer: dvrentity.ManufacturerDahua,
				Status:       dvrentity.DvrStatusOffline,
			},
		}},
		Cameras:           cameraRepo,
		BulkOperationJobs: jobRepo,
		GlobalTimeout:     time.Second,
		Now: func() time.Time {
			return now
		},
		Engine: liveEngineSpy{
			discoverDvrCatalogFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.DiscoverDvrCatalogInput) (bool, interfaces.DvrCatalogSnapshot, string, error) {
				if in.Dvr.ID == 10 {
					return false, interfaces.DvrCatalogSnapshot{}, "", errors.New("engine indisponível")
				}
				return true, interfaces.DvrCatalogSnapshot{
					ReportedChannels: 4,
					NamedChannels:    1,
					Cameras: []interfaces.DiscoveredCamera{
						{Channel: 1, Name: "Cam", ReadOK: true},
					},
				}, "", nil
			},
		},
	}

	result, err := u.RunDvrSyncApplyBatchJob(context.Background(), requestcontext.RequestContext{UserID: 88}, DvrSyncApplyBatchJobParams{
		DvrIDs: []uint64{9, 10},
	})
	if err != nil {
		t.Fatalf("RunDvrSyncApplyBatchJob error: %v", err)
	}

	if result.Job.Status != "failed" || result.Job.SucceededItems != 0 || result.Job.FailedItems != 2 || result.Job.ProcessedItems != 2 {
		t.Fatalf("job=%+v", result.Job)
	}
	if len(result.Items) != 2 {
		t.Fatalf("items=%d", len(result.Items))
	}
	if result.Items[0].Status != "error" || result.Items[1].Status != "error" {
		t.Fatalf("items=%+v", result.Items)
	}
}
