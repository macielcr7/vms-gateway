package vmsops

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type dvrSyncPreviewBatchDvrsRepoSpy struct {
	items map[uint64]dvrentity.Dvr
}

func (r dvrSyncPreviewBatchDvrsRepoSpy) ListDvrs(context.Context, requestcontext.RequestContext, pagination.Pagination, dvrentity.DvrStatus, string) ([]dvrentity.Dvr, pagination.Meta, error) {
	panic("not used")
}

func (r dvrSyncPreviewBatchDvrsRepoSpy) GetDvr(context.Context, requestcontext.RequestContext, uint64) (dvrentity.Dvr, error) {
	panic("not used")
}

func (r dvrSyncPreviewBatchDvrsRepoSpy) CreateDvr(context.Context, requestcontext.RequestContext, dvrentity.Dvr, string) (dvrentity.Dvr, error) {
	panic("not used")
}

func (r dvrSyncPreviewBatchDvrsRepoSpy) UpdateDvr(_ context.Context, _ requestcontext.RequestContext, dvrID uint64, patch dvrentity.DvrPatch) (dvrentity.Dvr, error) {
	item, ok := r.items[dvrID]
	if !ok {
		return dvrentity.Dvr{}, errors.New("not found")
	}
	if patch.Model != nil {
		item.Model = *patch.Model
	}
	if patch.FirmwareVersion != nil {
		item.FirmwareVersion = *patch.FirmwareVersion
	}
	if patch.SerialNumber != nil {
		item.SerialNumber = *patch.SerialNumber
	}
	if patch.MaxChannels != nil {
		item.MaxChannels = *patch.MaxChannels
	}
	r.items[dvrID] = item
	return item, nil
}

func (r dvrSyncPreviewBatchDvrsRepoSpy) DeleteDvr(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("not used")
}

func (r dvrSyncPreviewBatchDvrsRepoSpy) GetDvrRuntime(_ context.Context, _ requestcontext.RequestContext, dvrID uint64) (dvrentity.Dvr, error) {
	item, ok := r.items[dvrID]
	if !ok {
		return dvrentity.Dvr{}, errors.New("not found")
	}
	return item, nil
}

func TestRunDvrSyncPreviewBatchJob_Completes(t *testing.T) {
	now := time.Date(2026, 4, 1, 18, 0, 0, 0, time.UTC)
	jobRepo := &bulkOperationJobRepoSpy{}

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
		}},
		Cameras:           fakeCamerasRepo{},
		BulkOperationJobs: jobRepo,
		GlobalTimeout:     time.Second,
		Now: func() time.Time {
			return now
		},
		Engine: liveEngineSpy{
			discoverDvrCatalogFn: func(_ context.Context, _ requestcontext.RequestContext, _ interfaces.DiscoverDvrCatalogInput) (bool, interfaces.DvrCatalogSnapshot, string, error) {
				return true, interfaces.DvrCatalogSnapshot{
					ReportedChannels: 8,
					NamedChannels:    1,
					SoftwareVersion:  "V4.0.1",
					SerialNumber:     "SN-7",
					Cameras: []interfaces.DiscoveredCamera{
						{Channel: 1, Name: "Cam Norte", ReadOK: true},
					},
				}, "", nil
			},
		},
	}

	result, err := u.RunDvrSyncPreviewBatchJob(context.Background(), requestcontext.RequestContext{UserID: 77}, DvrSyncPreviewBatchJobParams{
		DvrIDs: []uint64{7},
	})
	if err != nil {
		t.Fatalf("RunDvrSyncPreviewBatchJob error: %v", err)
	}

	if len(jobRepo.createParams) != 1 {
		t.Fatalf("create calls=%d", len(jobRepo.createParams))
	}
	if jobRepo.createParams[0].OperationKind != bulkOperationKindDvrSyncPreviewBatch {
		t.Fatalf("operation kind=%s", jobRepo.createParams[0].OperationKind)
	}
	if len(result.Items) != 1 {
		t.Fatalf("items=%d", len(result.Items))
	}
	if result.Items[0].Status != "ready" {
		t.Fatalf("status=%s", result.Items[0].Status)
	}
	if result.Items[0].Preview == nil {
		t.Fatalf("expected preview")
	}
	if result.Job.Status != "completed" || result.Job.SucceededItems != 1 || result.Job.FailedItems != 0 {
		t.Fatalf("job=%+v", result.Job)
	}
}

func TestRunDvrSyncPreviewBatchJob_PartialFailure(t *testing.T) {
	now := time.Date(2026, 4, 1, 18, 10, 0, 0, time.UTC)
	jobRepo := &bulkOperationJobRepoSpy{}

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
		Cameras:           fakeCamerasRepo{},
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

	result, err := u.RunDvrSyncPreviewBatchJob(context.Background(), requestcontext.RequestContext{UserID: 88}, DvrSyncPreviewBatchJobParams{
		DvrIDs: []uint64{9, 10},
	})
	if err != nil {
		t.Fatalf("RunDvrSyncPreviewBatchJob error: %v", err)
	}

	if result.Job.Status != "partial" || result.Job.SucceededItems != 1 || result.Job.FailedItems != 1 {
		t.Fatalf("job=%+v", result.Job)
	}
	if len(result.Items) != 2 {
		t.Fatalf("items=%d", len(result.Items))
	}
	if result.Items[1].Status != "error" {
		t.Fatalf("item status=%s", result.Items[1].Status)
	}
}
