package vmsops

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type cameraImportRepoSpy struct {
	createInputs []cameraentity.Camera
	createErrBy  map[string]error
}

func (s *cameraImportRepoSpy) ListCameras(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, cameraentity.CameraStatus, uint32) ([]cameraentity.Camera, pagination.Meta, error) {
	panic("unexpected call")
}

func (s *cameraImportRepoSpy) GetCamera(context.Context, requestcontext.RequestContext, uint64) (cameraentity.Camera, error) {
	panic("unexpected call")
}

func (s *cameraImportRepoSpy) CreateCamera(_ context.Context, _ requestcontext.RequestContext, in cameraentity.Camera) (cameraentity.Camera, error) {
	s.createInputs = append(s.createInputs, in)
	key := cameraImportRepoSpyKey(in)
	if err := s.createErrBy[key]; err != nil {
		return cameraentity.Camera{}, err
	}
	in.ID = uint64(200 + len(s.createInputs))
	return in, nil
}

func (s *cameraImportRepoSpy) UpdateCamera(context.Context, requestcontext.RequestContext, uint64, cameraentity.CameraPatch) (cameraentity.Camera, error) {
	panic("unexpected call")
}

func (s *cameraImportRepoSpy) DeleteCamera(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("unexpected call")
}

func (s *cameraImportRepoSpy) ListCamerasByDvr(context.Context, requestcontext.RequestContext, uint64) ([]cameraentity.Camera, error) {
	panic("unexpected call")
}

func cameraImportRepoSpyKey(in cameraentity.Camera) string {
	return fmt.Sprintf("%d|%d|%s", in.DvrID, in.Channel, in.Name)
}

func TestRunCameraImportJob_CompletesAndPersistsItems(t *testing.T) {
	now := time.Date(2026, 4, 1, 16, 0, 0, 0, time.UTC)
	jobRepo := &bulkOperationJobRepoSpy{}
	cameraRepo := &cameraImportRepoSpy{createErrBy: map[string]error{}}

	u := Usecase{
		Cameras:           cameraRepo,
		BulkOperationJobs: jobRepo,
		Now: func() time.Time {
			return now
		},
	}

	job, err := u.RunCameraImportJob(context.Background(), requestcontext.RequestContext{UserID: 41}, CameraImportJobParams{
		SourceName: "cameras.csv",
		Rows: []CameraImportJobRowParams{
			{
				RowNumber: 2,
				Camera: cameraentity.Camera{
					DvrID:            3,
					Channel:          1,
					Name:             "Cam Norte",
					StreamType:       cameraentity.StreamTypeMain,
					Status:           cameraentity.CameraStatusActive,
					RecordingEnabled: true,
					StreamingEnabled: true,
				},
			},
			{
				RowNumber: 3,
				Camera: cameraentity.Camera{
					DvrID:                   3,
					Channel:                 2,
					Name:                    "Cam Sul",
					StreamType:              cameraentity.StreamTypeSub,
					Status:                  cameraentity.CameraStatusActive,
					RecordingEnabled:        true,
					StreamingEnabled:        true,
					ContinuousStreamEnabled: true,
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("RunCameraImportJob error: %v", err)
	}

	if len(jobRepo.createParams) != 1 {
		t.Fatalf("create calls=%d", len(jobRepo.createParams))
	}
	if jobRepo.createParams[0].OperationKind != bulkOperationKindCameraImport {
		t.Fatalf("operation kind=%s", jobRepo.createParams[0].OperationKind)
	}
	if jobRepo.createParams[0].ScopeKind != bulkOperationScopeKindUser || jobRepo.createParams[0].ScopeID != 41 {
		t.Fatalf("scope=%s/%d", jobRepo.createParams[0].ScopeKind, jobRepo.createParams[0].ScopeID)
	}
	if len(jobRepo.updateItems) != 2 {
		t.Fatalf("updateItems=%d", len(jobRepo.updateItems))
	}
	if len(cameraRepo.createInputs) != 2 {
		t.Fatalf("createInputs=%d", len(cameraRepo.createInputs))
	}
	if job.Status != "completed" || job.SucceededItems != 2 || job.FailedItems != 0 {
		t.Fatalf("job=%+v", job)
	}
}

func TestRunCameraImportJob_PartialFailure(t *testing.T) {
	now := time.Date(2026, 4, 1, 16, 10, 0, 0, time.UTC)
	jobRepo := &bulkOperationJobRepoSpy{}
	cameraRepo := &cameraImportRepoSpy{
		createErrBy: map[string]error{
			cameraImportRepoSpyKey(cameraentity.Camera{
				DvrID:            3,
				Channel:          2,
				Name:             "Cam Sul",
				StreamType:       cameraentity.StreamTypeSub,
				Status:           cameraentity.CameraStatusActive,
				RecordingEnabled: true,
				StreamingEnabled: true,
			}): errors.New("conflict"),
		},
	}

	u := Usecase{
		Cameras:           cameraRepo,
		BulkOperationJobs: jobRepo,
		Now: func() time.Time {
			return now
		},
	}

	job, err := u.RunCameraImportJob(context.Background(), requestcontext.RequestContext{UserID: 52}, CameraImportJobParams{
		Rows: []CameraImportJobRowParams{
			{
				RowNumber: 2,
				Camera: cameraentity.Camera{
					DvrID:            3,
					Channel:          1,
					Name:             "Cam Norte",
					StreamType:       cameraentity.StreamTypeMain,
					Status:           cameraentity.CameraStatusActive,
					RecordingEnabled: true,
					StreamingEnabled: true,
				},
			},
			{
				RowNumber: 3,
				Camera: cameraentity.Camera{
					DvrID:            3,
					Channel:          2,
					Name:             "Cam Sul",
					StreamType:       cameraentity.StreamTypeSub,
					Status:           cameraentity.CameraStatusActive,
					RecordingEnabled: true,
					StreamingEnabled: true,
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("RunCameraImportJob error: %v", err)
	}

	if job.Status != "partial" || job.SucceededItems != 1 || job.FailedItems != 1 {
		t.Fatalf("job=%+v", job)
	}
	if job.StatusMessage != "1 câmera(s) criada(s) e 1 falha(s)." {
		t.Fatalf("status message=%q", job.StatusMessage)
	}
}
