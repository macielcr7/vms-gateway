package vmsops

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type dvrImportRepoSpy struct {
	createInputs []struct {
		in       dvrentity.Dvr
		password string
	}
	createErrByIP map[string]error
}

func (s *dvrImportRepoSpy) ListDvrs(context.Context, requestcontext.RequestContext, pagination.Pagination, dvrentity.DvrStatus, string) ([]dvrentity.Dvr, pagination.Meta, error) {
	panic("unexpected call")
}

func (s *dvrImportRepoSpy) GetDvr(context.Context, requestcontext.RequestContext, uint64) (dvrentity.Dvr, error) {
	panic("unexpected call")
}

func (s *dvrImportRepoSpy) CreateDvr(_ context.Context, _ requestcontext.RequestContext, in dvrentity.Dvr, password string) (dvrentity.Dvr, error) {
	s.createInputs = append(s.createInputs, struct {
		in       dvrentity.Dvr
		password string
	}{in: in, password: password})
	if err := s.createErrByIP[in.IPAddress]; err != nil {
		return dvrentity.Dvr{}, err
	}
	in.ID = uint64(100 + len(s.createInputs))
	return in, nil
}

func (s *dvrImportRepoSpy) UpdateDvr(context.Context, requestcontext.RequestContext, uint64, dvrentity.DvrPatch) (dvrentity.Dvr, error) {
	panic("unexpected call")
}

func (s *dvrImportRepoSpy) DeleteDvr(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("unexpected call")
}

func (s *dvrImportRepoSpy) GetDvrRuntime(context.Context, requestcontext.RequestContext, uint64) (dvrentity.Dvr, error) {
	panic("unexpected call")
}

func TestRunDvrImportJob_CompletesAndPersistsItems(t *testing.T) {
	now := time.Date(2026, 4, 1, 15, 0, 0, 0, time.UTC)
	jobRepo := &bulkOperationJobRepoSpy{}
	dvrRepo := &dvrImportRepoSpy{createErrByIP: map[string]error{}}
	logs := &activityLogRepoSpy{}

	u := Usecase{
		Dvrs:              dvrRepo,
		BulkOperationJobs: jobRepo,
		ActivityLogs:      logs,
		Now: func() time.Time {
			return now
		},
	}

	job, err := u.RunDvrImportJob(context.Background(), requestcontext.RequestContext{UserID: 19}, DvrImportJobParams{
		SourceName: "dvrs.csv",
		Rows: []DvrImportJobRowParams{
			{
				RowNumber: 2,
				Dvr: dvrentity.Dvr{
					Name:         "DVR Norte",
					IPAddress:    "10.0.0.10",
					Username:     "admin",
					Manufacturer: "hikvision",
				},
				Password: "123456",
			},
			{
				RowNumber: 3,
				Dvr: dvrentity.Dvr{
					Name:         "DVR Sul",
					IPAddress:    "10.0.0.11",
					Username:     "admin",
					Manufacturer: "dahua",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("RunDvrImportJob error: %v", err)
	}

	if len(jobRepo.createParams) != 1 {
		t.Fatalf("create calls=%d", len(jobRepo.createParams))
	}
	if jobRepo.createParams[0].OperationKind != bulkOperationKindDvrImport {
		t.Fatalf("operation kind=%s", jobRepo.createParams[0].OperationKind)
	}
	if jobRepo.createParams[0].ScopeKind != bulkOperationScopeKindUser || jobRepo.createParams[0].ScopeID != 19 {
		t.Fatalf("scope=%s/%d", jobRepo.createParams[0].ScopeKind, jobRepo.createParams[0].ScopeID)
	}
	if len(jobRepo.updateItems) != 2 {
		t.Fatalf("updateItems=%d", len(jobRepo.updateItems))
	}
	if len(dvrRepo.createInputs) != 2 {
		t.Fatalf("createInputs=%d", len(dvrRepo.createInputs))
	}
	if job.Status != "completed" || job.SucceededItems != 2 || job.FailedItems != 0 {
		t.Fatalf("job=%+v", job)
	}
	if len(logs.inputs) != 1 {
		t.Fatalf("audit logs=%d", len(logs.inputs))
	}
	if logs.inputs[0].Action != auditActionBulkOperationJobCreated {
		t.Fatalf("action=%s", logs.inputs[0].Action)
	}
	var details map[string]any
	if err := json.Unmarshal([]byte(logs.inputs[0].DetailsJSON), &details); err != nil {
		t.Fatalf("invalid details_json: %v", err)
	}
	if details["operation_kind"] != bulkOperationKindDvrImport || details["source_name"] != "dvrs.csv" {
		t.Fatalf("details=%+v", details)
	}
}

func TestRunDvrImportJob_PartialFailure(t *testing.T) {
	now := time.Date(2026, 4, 1, 15, 10, 0, 0, time.UTC)
	jobRepo := &bulkOperationJobRepoSpy{}
	dvrRepo := &dvrImportRepoSpy{
		createErrByIP: map[string]error{
			"10.0.0.11": errors.New("conflict"),
		},
	}

	u := Usecase{
		Dvrs:              dvrRepo,
		BulkOperationJobs: jobRepo,
		Now: func() time.Time {
			return now
		},
	}

	job, err := u.RunDvrImportJob(context.Background(), requestcontext.RequestContext{UserID: 22}, DvrImportJobParams{
		Rows: []DvrImportJobRowParams{
			{
				RowNumber: 2,
				Dvr: dvrentity.Dvr{
					Name:         "DVR Norte",
					IPAddress:    "10.0.0.10",
					Username:     "admin",
					Manufacturer: "hikvision",
				},
			},
			{
				RowNumber: 3,
				Dvr: dvrentity.Dvr{
					Name:         "DVR Sul",
					IPAddress:    "10.0.0.11",
					Username:     "admin",
					Manufacturer: "dahua",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("RunDvrImportJob error: %v", err)
	}

	if job.Status != "partial" || job.SucceededItems != 1 || job.FailedItems != 1 {
		t.Fatalf("job=%+v", job)
	}
	if job.StatusMessage != "1 DVR(s) criado(s) e 1 falha(s)." {
		t.Fatalf("status message=%q", job.StatusMessage)
	}
}
