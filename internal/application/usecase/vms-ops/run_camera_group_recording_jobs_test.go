package vmsops

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	recordingprofile "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_profile"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
)

func TestRunCameraGroupRecordingScheduleJob_CompletesAndPersistsItems(t *testing.T) {
	now := time.Date(2026, 4, 1, 13, 0, 0, 0, time.UTC)
	jobRepo := &bulkOperationJobRepoSpy{}
	scheduleRepo := &recordingScheduleBatchRepoSpy{
		listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
			21: {{
				ID:           301,
				CameraID:     21,
				DvrID:        10,
				ScheduleName: "Expediente",
			}},
			22: {},
		},
		createErrByCamera: map[uint64]error{},
		updateErrByID:     map[uint64]error{},
	}
	groupRepo := &cameraGroupBindingRepoSpy{
		items: []cameragroupentity.CameraGroup{{
			ID:        7,
			DvrID:     10,
			CameraIDs: []uint64{21, 0, 21, 22},
		}},
	}
	bindings := &recordingPolicyBindingRepoSpy{}
	logs := &activityLogRepoSpy{}

	u := Usecase{
		CameraGroups:            groupRepo,
		RecordingPolicyBindings: bindings,
		RecordingSchedules:      scheduleRepo,
		BulkOperationJobs:       jobRepo,
		ActivityLogs:            logs,
		Now: func() time.Time {
			return now
		},
	}

	job, err := u.RunCameraGroupRecordingScheduleJob(context.Background(), requestcontext.RequestContext{UserID: 55}, 7, CameraGroupRecordingScheduleBatchParams{
		ScheduleName:  "Expediente",
		RetentionDays: 45,
		Enabled:       true,
		StartTime:     "08:00:00",
		EndTime:       "18:00:00",
		DaysOfWeek:    []uint32{1, 2, 3, 4, 5},
		Status:        "active",
	})
	if err != nil {
		t.Fatalf("RunCameraGroupRecordingScheduleJob error: %v", err)
	}

	if len(jobRepo.createParams) != 1 {
		t.Fatalf("create calls=%d", len(jobRepo.createParams))
	}
	if jobRepo.createParams[0].OperationKind != bulkOperationKindCameraGroupRecordingSchedule {
		t.Fatalf("operation kind=%s", jobRepo.createParams[0].OperationKind)
	}
	if len(jobRepo.createParams[0].Items) != 2 {
		t.Fatalf("items=%d", len(jobRepo.createParams[0].Items))
	}
	// The job reads its targets once. Matching the existing schedule reads all
	// visible groups to resolve the camera's effective recording policy.
	if groupRepo.listCalls != 2 {
		t.Fatalf("expected one target read and one policy resolution read, got %d", groupRepo.listCalls)
	}
	if len(jobRepo.updateItems) != 0 || len(jobRepo.completions) != 1 || len(jobRepo.completions[0].Items) != 2 {
		t.Fatalf("expected two results in one completion, got completions=%+v individual updates=%d", jobRepo.completions, len(jobRepo.updateItems))
	}
	if items := jobRepo.completions[0].Items; items[0].ResourceID != 21 || items[0].ResultMessage != "Agenda #301 atualizada." || items[1].ResourceID != 22 || items[1].Status != "completed" {
		t.Fatalf("unexpected item results: %+v", items)
	}
	if job.Status != "completed" {
		t.Fatalf("status=%s", job.Status)
	}
	if job.SucceededItems != 2 || job.FailedItems != 0 || job.ProcessedItems != 2 {
		t.Fatalf("job=%+v", job)
	}
	if job.StatusMessage != "1 criada(s), 1 atualizada(s) e 0 falha(s)." {
		t.Fatalf("status message=%q", job.StatusMessage)
	}
	if len(bindings.deletes) != 1 || bindings.deletes[0].scopeKind != "camera_group" || bindings.deletes[0].scopeID != 7 {
		t.Fatalf("deletes=%+v", bindings.deletes)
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
	if details["operation_kind"] != bulkOperationKindCameraGroupRecordingSchedule || details["schedule_name"] != "Expediente" {
		t.Fatalf("details=%+v", details)
	}
}

func TestRunCameraGroupRecordingProfileApplyJob_CompletesAndPersistsItems(t *testing.T) {
	now := time.Date(2026, 4, 1, 14, 0, 0, 0, time.UTC)
	stored := []recordingprofile.Profile{{
		ID:            9,
		Name:          "Noturno",
		RetentionDays: 60,
		Enabled:       true,
		Status:        "active",
		StartTime:     "22:00:00",
		EndTime:       "06:00:00",
		DaysOfWeek:    []uint32{1, 2, 3, 4, 5, 6, 7},
	}}

	jobRepo := &bulkOperationJobRepoSpy{}
	scheduleRepo := &recordingScheduleBatchRepoSpy{
		listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
			21: {},
			22: {},
		},
		createErrByCamera: map[uint64]error{},
		updateErrByID:     map[uint64]error{},
	}
	groupRepo := &cameraGroupBindingRepoSpy{
		items: []cameragroupentity.CameraGroup{{
			ID:        7,
			DvrID:     10,
			CameraIDs: []uint64{21, 22},
		}},
	}
	bindings := &recordingPolicyBindingRepoSpy{}

	u := Usecase{
		RecordingPolicies:       &fakeRecordingPoliciesRepo{items: stored},
		CameraGroups:            groupRepo,
		RecordingPolicyBindings: bindings,
		RecordingSchedules:      scheduleRepo,
		BulkOperationJobs:       jobRepo,
		Now: func() time.Time {
			return now
		},
	}

	job, err := u.RunCameraGroupRecordingProfileApplyJob(context.Background(), requestcontext.RequestContext{UserID: 44}, 7, 9)
	if err != nil {
		t.Fatalf("RunCameraGroupRecordingProfileApplyJob error: %v", err)
	}

	if len(jobRepo.createParams) != 1 {
		t.Fatalf("create calls=%d", len(jobRepo.createParams))
	}
	if jobRepo.createParams[0].OperationKind != bulkOperationKindCameraGroupRecordingProfile {
		t.Fatalf("operation kind=%s", jobRepo.createParams[0].OperationKind)
	}
	if groupRepo.listCalls != 1 {
		t.Fatalf("group read %d times while creating and executing the job", groupRepo.listCalls)
	}
	if len(jobRepo.updateItems) != 0 || len(jobRepo.completions) != 1 || len(jobRepo.completions[0].Items) != 2 {
		t.Fatalf("expected two results in one completion, got completions=%+v individual updates=%d", jobRepo.completions, len(jobRepo.updateItems))
	}
	if job.Status != "completed" {
		t.Fatalf("status=%s", job.Status)
	}
	if job.SucceededItems != 2 || job.FailedItems != 0 || job.ProcessedItems != 2 {
		t.Fatalf("job=%+v", job)
	}
	if job.StatusMessage != "2 criada(s), 0 atualizada(s) e 0 falha(s)." {
		t.Fatalf("status message=%q", job.StatusMessage)
	}
	if len(bindings.upserts) != 1 || bindings.upserts[0].ScopeKind != "camera_group" || bindings.upserts[0].ScopeID != 7 || bindings.upserts[0].RecordingPolicyID != 9 || bindings.upserts[0].RetentionDays != 60 {
		t.Fatalf("upserts=%+v", bindings.upserts)
	}
	if len(scheduleRepo.created) != 2 || scheduleRepo.created[0].RetentionDays != 0 || scheduleRepo.created[1].RetentionDays != 0 {
		t.Fatalf("created=%+v", scheduleRepo.created)
	}
}
