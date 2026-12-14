package vmsops

import (
	"context"
	"reflect"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bulkjobentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/bulk_operation_job"
	bulkjobrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/bulk_operation_job"
)

func TestProcessDvrImportJobResumesAcrossPaginatedResults(t *testing.T) {
	jobs := &pagedImportJobRepo{
		bulkOperationJobRepoSpy: bulkOperationJobRepoSpy{job: bulkjobentity.Job{ID: 7, Status: "pending"}},
		pages: map[uint64]bulkjobrepo.ItemPage{
			0: {
				Items: []bulkjobentity.JobItem{{
					ID:            11,
					ResourceID:    1,
					ResourceKind:  bulkOperationResourceKindDvrImportRecord,
					Status:        "completed",
					ResultMessage: mustMarshalDvrImportJobItemResult(dvrImportJobItemResult{DvrStatus: dvrImportRecordStatusCompleted}),
				}},
				NextAfterItemID: 11,
			},
			11: {
				Items: []bulkjobentity.JobItem{{
					ID:            12,
					ResourceID:    2,
					ResourceKind:  bulkOperationResourceKindDvrImportRecord,
					Status:        "failed",
					ResultMessage: mustMarshalDvrImportJobItemResult(dvrImportJobItemResult{DvrStatus: dvrImportRecordStatusFailed}),
				}},
			},
		},
	}
	dvrs := &dvrImportRepoSpy{}
	u := Usecase{BulkOperationJobs: jobs, Dvrs: dvrs, Cameras: &cameraImportRepoSpy{}}
	err := u.ProcessDvrImportJob(t.Context(), requestcontext.RequestContext{}, interfaces.DvrImportJobMessage{
		JobID:   7,
		Records: []interfaces.DvrImportJobMessageRecord{{ResourceID: 1}, {ResourceID: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(jobs.cursors, []uint64{0, 11}) {
		t.Fatalf("job page cursors = %v", jobs.cursors)
	}
	if len(dvrs.createInputs) != 0 || len(jobs.updateItems) != 0 {
		t.Fatal("persisted results were reprocessed")
	}
	if jobs.job.Status != "partial" || jobs.job.ProcessedItems != 2 || jobs.job.SucceededItems != 1 || jobs.job.FailedItems != 1 {
		t.Fatalf("job counters did not include both pages: %+v", jobs.job)
	}
	for _, call := range jobs.updateParams {
		if call.params.IncludeItems {
			t.Fatal("worker reloaded inline items when updating the summary")
		}
	}
}

type pagedImportJobRepo struct {
	bulkOperationJobRepoSpy
	pages   map[uint64]bulkjobrepo.ItemPage
	cursors []uint64
}

func (r *pagedImportJobRepo) ListBulkOperationJobItems(_ context.Context, _ requestcontext.RequestContext, _, afterID uint64, _ uint32) (bulkjobrepo.ItemPage, error) {
	r.cursors = append(r.cursors, afterID)
	return r.pages[afterID], nil
}
