package vmsops

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	recordingprofile "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_profile"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
)

type fakeRecordingPoliciesRepo struct {
	items         []recordingprofile.Profile
	listErr       error
	replaceErr    error
	replaceCalled bool
}

func (f *fakeRecordingPoliciesRepo) ListRecordingPolicies(context.Context, requestcontext.RequestContext) ([]recordingprofile.Profile, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return append([]recordingprofile.Profile(nil), f.items...), nil
}

func (f *fakeRecordingPoliciesRepo) ReplaceRecordingPolicies(_ context.Context, _ requestcontext.RequestContext, items []recordingprofile.Profile) error {
	if f.replaceErr != nil {
		return f.replaceErr
	}
	f.replaceCalled = true
	f.items = append([]recordingprofile.Profile(nil), items...)
	return nil
}

func TestRecordingProfiles_CreateListUpdateDelete(t *testing.T) {
	repo := &fakeRecordingPoliciesRepo{}
	now := time.Date(2026, 3, 31, 15, 4, 5, 0, time.UTC)
	logs := &activityLogRepoSpy{}
	uc := Usecase{
		RecordingPolicies: repo,
		ActivityLogs:      logs,
		Now: func() time.Time {
			return now
		},
	}
	rctx := requestcontext.RequestContext{UserID: 17}

	created, err := uc.CreateRecordingProfile(context.Background(), rctx, recordingprofile.Params{
		Name:       "Expediente",
		Enabled:    true,
		Status:     "active",
		StartTime:  "08:00",
		EndTime:    "18:00",
		DaysOfWeek: []uint32{1, 2, 3, 4, 5},
	})
	if err != nil {
		t.Fatalf("CreateRecordingProfile error: %v", err)
	}
	if created.ID == 0 || created.CreatedBy != 17 || created.UpdatedBy != 17 {
		t.Fatalf("created=%+v", created)
	}

	items, err := uc.ListRecordingProfiles(context.Background(), rctx)
	if err != nil {
		t.Fatalf("ListRecordingProfiles error: %v", err)
	}
	if len(items) != 1 || items[0].Name != "Expediente" {
		t.Fatalf("items=%+v", items)
	}

	updated, err := uc.UpdateRecordingProfile(context.Background(), requestcontext.RequestContext{UserID: 23}, created.ID, recordingprofile.Params{
		Name:        "Expediente estendido",
		Description: "Cobertura do turno principal",
		Enabled:     false,
		Status:      "inactive",
		StartTime:   "07:00",
		EndTime:     "19:00",
		DaysOfWeek:  []uint32{1, 2, 3, 4, 5, 6},
	})
	if err != nil {
		t.Fatalf("UpdateRecordingProfile error: %v", err)
	}
	if updated.Name != "Expediente estendido" || updated.UpdatedBy != 23 || updated.Status != "inactive" {
		t.Fatalf("updated=%+v", updated)
	}

	deleted, err := uc.DeleteRecordingProfile(context.Background(), rctx, created.ID)
	if err != nil {
		t.Fatalf("DeleteRecordingProfile error: %v", err)
	}
	if !deleted {
		t.Fatal("expected deleted=true")
	}

	items, err = uc.ListRecordingProfiles(context.Background(), rctx)
	if err != nil {
		t.Fatalf("ListRecordingProfiles error: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("items=%+v", items)
	}
	if len(logs.inputs) != 3 {
		t.Fatalf("audit logs=%d", len(logs.inputs))
	}
	if logs.inputs[0].Action != auditActionRecordingProfileCreated || logs.inputs[1].Action != auditActionRecordingProfileUpdated || logs.inputs[2].Action != auditActionRecordingProfileDeleted {
		t.Fatalf("actions=%+v", logs.inputs)
	}
}

func TestRecordingProfiles_CreateRejectsDuplicateName(t *testing.T) {
	initial := []recordingprofile.Profile{{
		ID:         1,
		Name:       "Expediente",
		Enabled:    true,
		Status:     "active",
		StartTime:  "08:00:00",
		EndTime:    "18:00:00",
		DaysOfWeek: []uint32{1, 2, 3, 4, 5},
	}}

	uc := Usecase{RecordingPolicies: &fakeRecordingPoliciesRepo{items: initial}}
	_, err := uc.CreateRecordingProfile(context.Background(), requestcontext.RequestContext{}, recordingprofile.Params{
		Name:       "expediente",
		Enabled:    true,
		Status:     "active",
		StartTime:  "08:00",
		EndTime:    "18:00",
		DaysOfWeek: []uint32{1, 2, 3, 4, 5},
	})
	if !errors.Is(err, interfaces.ErrConflict) {
		t.Fatalf("err=%v", err)
	}
}

func TestRecordingProfiles_ApplyToCameraGroupUsesSavedProfile(t *testing.T) {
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

	repo := &recordingScheduleBatchRepoSpy{
		listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
			21: {},
			22: {},
		},
		createErrByCamera: map[uint64]error{},
		updateErrByID:     map[uint64]error{},
	}
	groups := &cameraGroupBindingRepoSpy{
		items: []cameragroupentity.CameraGroup{{
			ID:        7,
			DvrID:     10,
			CameraIDs: []uint64{21, 22},
		}},
	}
	bindings := &recordingPolicyBindingRepoSpy{}
	uc := Usecase{
		RecordingPolicies:       &fakeRecordingPoliciesRepo{items: stored},
		CameraGroups:            groups,
		RecordingPolicyBindings: bindings,
		RecordingSchedules:      repo,
	}

	result, err := uc.ApplyRecordingProfileToCameraGroup(context.Background(), requestcontext.RequestContext{UserID: 44}, 7, 9)
	if err != nil {
		t.Fatalf("ApplyRecordingProfileToCameraGroup error: %v", err)
	}
	if result.Created != 2 || result.Failed != 0 {
		t.Fatalf("result=%+v", result)
	}
	if len(repo.created) != 2 || repo.created[0].ScheduleName != "Noturno" || repo.created[0].UserID != 44 {
		t.Fatalf("created=%+v", repo.created)
	}
	if repo.created[0].ProfileID != 0 || repo.created[1].ProfileID != 0 {
		t.Fatalf("created=%+v", repo.created)
	}
	if repo.created[0].RetentionDays != 0 || repo.created[1].RetentionDays != 0 {
		t.Fatalf("created=%+v", repo.created)
	}
	if len(bindings.upserts) != 1 || bindings.upserts[0].ScopeKind != "camera_group" || bindings.upserts[0].ScopeID != 7 || bindings.upserts[0].RecordingPolicyID != 9 {
		t.Fatalf("upserts=%+v", bindings.upserts)
	}
}

func TestRecordingProfiles_ApplyToCameraPrefersExplicitProfileBinding(t *testing.T) {
	stored := []recordingprofile.Profile{{
		ID:         9,
		Name:       "Noturno atualizado",
		Enabled:    true,
		Status:     "active",
		StartTime:  "22:00:00",
		EndTime:    "06:00:00",
		DaysOfWeek: []uint32{1, 2, 3, 4, 5, 6, 7},
	}}

	repo := &recordingScheduleBatchRepoSpy{
		listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
			21: {{
				ID:           501,
				CameraID:     21,
				DvrID:        10,
				ProfileID:    9,
				ScheduleName: "Noturno antigo",
			}},
		},
		createErrByCamera: map[uint64]error{},
		updateErrByID:     map[uint64]error{},
	}
	uc := Usecase{
		RecordingPolicies:       &fakeRecordingPoliciesRepo{items: stored},
		Cameras:                 fakeCamerasRepo{cams: []camera.Camera{{ID: 21, DvrID: 10}}},
		RecordingPolicyBindings: &recordingPolicyBindingRepoSpy{},
		RecordingSchedules:      repo,
		ActivityLogs:            &activityLogRepoSpy{},
	}

	result, err := uc.ApplyRecordingProfileToCamera(context.Background(), requestcontext.RequestContext{UserID: 55}, 21, 9)
	if err != nil {
		t.Fatalf("ApplyRecordingProfileToCamera error: %v", err)
	}
	if result.Operation != "updated" || result.Schedule.ID != 501 {
		t.Fatalf("result=%+v", result)
	}
	if len(repo.updated) != 1 || repo.updated[0].scheduleID != 501 {
		t.Fatalf("updated=%+v", repo.updated)
	}
	if repo.updated[0].params.ProfileID != 0 || repo.updated[0].params.ScheduleName != "Noturno atualizado" {
		t.Fatalf("updated=%+v", repo.updated)
	}
	if repo.updated[0].params.RetentionDays != 0 {
		t.Fatalf("updated=%+v", repo.updated)
	}
	if result.Schedule.ProfileID != 9 {
		t.Fatalf("result=%+v", result)
	}
	if len(repo.created) != 0 {
		t.Fatalf("created=%+v", repo.created)
	}
	if len(uc.RecordingPolicyBindings.(*recordingPolicyBindingRepoSpy).upserts) != 1 || uc.RecordingPolicyBindings.(*recordingPolicyBindingRepoSpy).upserts[0].ScopeKind != "camera" {
		t.Fatalf("upserts=%+v", uc.RecordingPolicyBindings.(*recordingPolicyBindingRepoSpy).upserts)
	}
	logs := uc.ActivityLogs.(*activityLogRepoSpy)
	if len(logs.inputs) != 1 {
		t.Fatalf("audit logs=%d", len(logs.inputs))
	}
	if logs.inputs[0].Action != auditActionRecordingProfileApplied {
		t.Fatalf("action=%s", logs.inputs[0].Action)
	}
	var details map[string]any
	if err := json.Unmarshal([]byte(logs.inputs[0].DetailsJSON), &details); err != nil {
		t.Fatalf("invalid details_json: %v", err)
	}
	if details["camera_id"] != float64(21) || details["profile_id"] != float64(9) || details["operation"] != "updated" {
		t.Fatalf("details=%+v", details)
	}
}

func TestRecordingProfiles_ListUsesRepositorySource(t *testing.T) {
	policies := &fakeRecordingPoliciesRepo{items: []recordingprofile.Profile{{
		ID:            9,
		Name:          "Noturno",
		RetentionDays: 60,
		Enabled:       true,
		Status:        "active",
		StartTime:     "22:00:00",
		EndTime:       "06:00:00",
		DaysOfWeek:    []uint32{1, 2, 3, 4, 5, 6, 7},
		CreatedBy:     7,
		UpdatedBy:     7,
	}}}

	uc := Usecase{RecordingPolicies: policies}

	items, err := uc.ListRecordingProfiles(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("ListRecordingProfiles error: %v", err)
	}
	if len(items) != 1 || items[0].ID != 9 || items[0].Name != "Noturno" {
		t.Fatalf("items=%+v", items)
	}
	if policies.replaceCalled {
		t.Fatal("did not expect replace on read-only list")
	}
}
