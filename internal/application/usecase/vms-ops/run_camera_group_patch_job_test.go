package vmsops

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
)

type bulkOperationJobRepoSpy struct {
	createParams []bulkjobrepo.CreateParams
	updateParams []struct {
		jobID  uint64
		params bulkjobrepo.UpdateParams
	}
	updateItems []struct {
		jobID        uint64
		resourceKind string
		resourceID   uint64
		params       bulkjobrepo.UpdateItemParams
	}
	completions []bulkjobrepo.CompleteParams
	job         bulkjobentity.Job
}

func (s *bulkOperationJobRepoSpy) CreateBulkOperationJob(_ context.Context, _ requestcontext.RequestContext, params bulkjobrepo.CreateParams) (bulkjobentity.Job, error) {
	s.createParams = append(s.createParams, params)
	s.job = bulkjobentity.Job{
		ID:            900,
		OperationKind: params.OperationKind,
		ScopeKind:     params.ScopeKind,
		ScopeID:       params.ScopeID,
		Status:        "pending",
		TotalItems:    uint32(len(params.Items)),
	}
	return s.job, nil
}

func (s *bulkOperationJobRepoSpy) GetBulkOperationJob(context.Context, requestcontext.RequestContext, uint64) (bulkjobentity.Job, error) {
	return s.job, nil
}

func (s *bulkOperationJobRepoSpy) GetBulkOperationJobSummary(context.Context, requestcontext.RequestContext, uint64) (bulkjobentity.Job, error) {
	job := s.job
	job.Items = nil
	return job, nil
}

func (s *bulkOperationJobRepoSpy) ListBulkOperationJobItems(context.Context, requestcontext.RequestContext, uint64, uint64, uint32) (bulkjobrepo.ItemPage, error) {
	return bulkjobrepo.ItemPage{Items: s.job.Items}, nil
}

func (s *bulkOperationJobRepoSpy) ListBulkOperationJobs(context.Context, requestcontext.RequestContext, bulkjobrepo.ListFilter, pagination.Pagination) ([]bulkjobentity.Job, pagination.Meta, error) {
	panic("unexpected call")
}

func (s *bulkOperationJobRepoSpy) UpdateBulkOperationJob(_ context.Context, _ requestcontext.RequestContext, jobID uint64, params bulkjobrepo.UpdateParams) (bulkjobentity.Job, error) {
	s.updateParams = append(s.updateParams, struct {
		jobID  uint64
		params bulkjobrepo.UpdateParams
	}{jobID: jobID, params: params})
	if params.Status != nil {
		s.job.Status = *params.Status
	}
	if params.StatusMessage != nil {
		s.job.StatusMessage = *params.StatusMessage
	}
	if params.TotalItems != nil {
		s.job.TotalItems = *params.TotalItems
	}
	if params.ProcessedItems != nil {
		s.job.ProcessedItems = *params.ProcessedItems
	}
	if params.SucceededItems != nil {
		s.job.SucceededItems = *params.SucceededItems
	}
	if params.FailedItems != nil {
		s.job.FailedItems = *params.FailedItems
	}
	if params.StartedAt != nil {
		s.job.StartedAt = *params.StartedAt
	}
	if params.CompletedAt != nil {
		s.job.CompletedAt = *params.CompletedAt
	}
	return s.job, nil
}

func (s *bulkOperationJobRepoSpy) UpdateBulkOperationJobItem(_ context.Context, _ requestcontext.RequestContext, jobID uint64, resourceKind string, resourceID uint64, params bulkjobrepo.UpdateItemParams) (bulkjobentity.JobItem, error) {
	s.updateItems = append(s.updateItems, struct {
		jobID        uint64
		resourceKind string
		resourceID   uint64
		params       bulkjobrepo.UpdateItemParams
	}{jobID: jobID, resourceKind: resourceKind, resourceID: resourceID, params: params})
	return bulkjobentity.JobItem{
		ID:           uint64(len(s.updateItems)),
		JobID:        jobID,
		ResourceKind: resourceKind,
		ResourceID:   resourceID,
		Status:       params.Status,
		ProcessedAt:  *params.ProcessedAt,
	}, nil
}

func (s *bulkOperationJobRepoSpy) CompleteBulkOperationJob(_ context.Context, _ requestcontext.RequestContext, _ uint64, params bulkjobrepo.CompleteParams) (bulkjobentity.Job, error) {
	s.completions = append(s.completions, params)
	s.job.Status = "completed"
	s.job.StatusMessage = params.StatusMessage
	s.job.ProcessedItems = uint32(len(params.Items))
	for _, item := range params.Items {
		if item.Status == "completed" {
			s.job.SucceededItems++
		} else {
			s.job.FailedItems++
		}
	}
	return s.job, nil
}

func TestRunCameraGroupPatchJob_CompletesAndPersistsItems(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	cameraRepo := &cameraBatchUpdateRepoSpy{}
	jobRepo := &bulkOperationJobRepoSpy{}
	logs := &activityLogRepoSpy{}
	u := Usecase{
		Cameras: cameraRepo,
		CameraGroups: cameraGroupListRepoStub{
			items: []cameragroupentity.CameraGroup{
				{ID: 7, CameraIDs: []uint64{21, 22, 21}},
			},
		},
		BulkOperationJobs: jobRepo,
		ActivityLogs:      logs,
		Now: func() time.Time {
			return now
		},
	}

	job, err := u.RunCameraGroupPatchJob(context.Background(), requestcontext.RequestContext{UserID: 15}, 7, cameraentity.CameraPatch{
		RecordingEnabled: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("RunCameraGroupPatchJob error: %v", err)
	}

	if len(jobRepo.createParams) != 1 {
		t.Fatalf("create calls=%d", len(jobRepo.createParams))
	}
	if jobRepo.createParams[0].OperationKind != bulkOperationKindCameraGroupPatch {
		t.Fatalf("operation kind=%s", jobRepo.createParams[0].OperationKind)
	}
	if len(jobRepo.createParams[0].Items) != 2 {
		t.Fatalf("items=%d", len(jobRepo.createParams[0].Items))
	}
	if len(jobRepo.updateItems) != 2 {
		t.Fatalf("updateItems=%d", len(jobRepo.updateItems))
	}
	if len(jobRepo.updateParams) != 2 {
		t.Fatalf("updateParams=%d", len(jobRepo.updateParams))
	}
	if job.Status != "completed" {
		t.Fatalf("status=%s", job.Status)
	}
	if job.SucceededItems != 2 || job.FailedItems != 0 || job.ProcessedItems != 2 {
		t.Fatalf("job=%+v", job)
	}
	if len(cameraRepo.inputs) != 2 {
		t.Fatalf("camera updates=%d", len(cameraRepo.inputs))
	}
	if len(logs.inputs) != 1 {
		t.Fatalf("audit logs=%d", len(logs.inputs))
	}
	if logs.inputs[0].Action != auditActionBulkOperationJobCreated {
		t.Fatalf("action=%s", logs.inputs[0].Action)
	}
	if logs.inputs[0].ResourceType != "bulk_operation_job" || logs.inputs[0].ResourceID != 900 {
		t.Fatalf("audit=%+v", logs.inputs[0])
	}
	var details map[string]any
	if err := json.Unmarshal([]byte(logs.inputs[0].DetailsJSON), &details); err != nil {
		t.Fatalf("invalid details_json: %v", err)
	}
	if details["operation_kind"] != bulkOperationKindCameraGroupPatch {
		t.Fatalf("details=%+v", details)
	}
}
