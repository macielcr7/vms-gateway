package vmsops

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	bindingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy_binding"
	recordingprofile "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_profile"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	recordingschedulerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
)

func TestCreateRecordingSchedule_ProfileScheduleUsesCameraBindingRetention(t *testing.T) {
	repo := &recordingScheduleBatchRepoSpy{
		createErrByCamera: map[uint64]error{},
		updateErrByID:     map[uint64]error{},
	}
	bindings := &recordingPolicyBindingRepoSpy{}
	uc := Usecase{
		Cameras:                 fakeCamerasRepo{cams: []camera.Camera{{ID: 21, DvrID: 10}}},
		RecordingSchedules:      repo,
		RecordingPolicyBindings: bindings,
	}

	item, err := uc.CreateRecordingSchedule(context.Background(), requestcontext.RequestContext{UserID: 55}, recordingschedulerepo.Params{
		DvrID:         10,
		CameraID:      21,
		ScheduleName:  "Noturno",
		ProfileID:     9,
		RetentionDays: 30,
		Enabled:       true,
		StartTime:     "22:00:00",
		EndTime:       "06:00:00",
		DaysOfWeek:    []uint32{1, 2, 3, 4, 5, 6, 7},
		Status:        "active",
	})
	if err != nil {
		t.Fatalf("CreateRecordingSchedule error: %v", err)
	}
	if len(repo.created) != 1 || repo.created[0].RetentionDays != 0 {
		t.Fatalf("created=%+v", repo.created)
	}
	if len(bindings.upserts) != 1 || bindings.upserts[0].ScopeKind != "camera" || bindings.upserts[0].ScopeID != 21 || bindings.upserts[0].RecordingPolicyID != 9 || bindings.upserts[0].RetentionDays != 30 {
		t.Fatalf("upserts=%+v", bindings.upserts)
	}
	if item.ProfileID != 9 || item.RetentionDays != 30 {
		t.Fatalf("item=%+v", item)
	}
}

func TestUpdateRecordingSchedule_ProfileScheduleUsesCameraBindingRetention(t *testing.T) {
	repo := &recordingScheduleBatchRepoSpy{
		createErrByCamera: map[uint64]error{},
		updateErrByID:     map[uint64]error{},
		listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
			21: {{
				ID:           501,
				DvrID:        10,
				CameraID:     21,
				ScheduleName: "Noturno antigo",
				ProfileID:    9,
				Status:       "active",
			}},
		},
	}
	bindings := &recordingPolicyBindingRepoSpy{}
	uc := Usecase{
		Cameras:                 fakeCamerasRepo{cams: []camera.Camera{{ID: 21, DvrID: 10}}},
		RecordingSchedules:      repo,
		RecordingPolicyBindings: bindings,
	}

	item, err := uc.UpdateRecordingSchedule(context.Background(), requestcontext.RequestContext{UserID: 55}, 501, recordingschedulerepo.Params{
		DvrID:         10,
		CameraID:      21,
		ScheduleName:  "Noturno atualizado",
		ProfileID:     9,
		RetentionDays: 45,
		Enabled:       true,
		StartTime:     "22:00:00",
		EndTime:       "06:00:00",
		DaysOfWeek:    []uint32{1, 2, 3, 4, 5, 6, 7},
		Status:        "active",
	})
	if err != nil {
		t.Fatalf("UpdateRecordingSchedule error: %v", err)
	}
	if len(repo.updated) != 1 || repo.updated[0].scheduleID != 501 || repo.updated[0].params.RetentionDays != 0 {
		t.Fatalf("updated=%+v", repo.updated)
	}
	if len(bindings.upserts) != 1 || bindings.upserts[0].ScopeKind != "camera" || bindings.upserts[0].ScopeID != 21 || bindings.upserts[0].RecordingPolicyID != 9 || bindings.upserts[0].RetentionDays != 45 {
		t.Fatalf("upserts=%+v", bindings.upserts)
	}
	if item.ProfileID != 9 || item.RetentionDays != 45 {
		t.Fatalf("item=%+v", item)
	}
}

func TestUpdateRecordingSchedule_CustomScheduleClearsCameraBinding(t *testing.T) {
	repo := &recordingScheduleBatchRepoSpy{
		createErrByCamera: map[uint64]error{},
		updateErrByID:     map[uint64]error{},
		listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
			21: {{
				ID:            501,
				DvrID:         10,
				CameraID:      21,
				ScheduleName:  "Noturno antigo",
				ProfileID:     9,
				RetentionDays: 0,
				Status:        "active",
			}},
		},
	}
	bindings := &recordingPolicyBindingRepoSpy{
		items: []bindingentity.Binding{{
			ScopeKind:         "camera",
			ScopeID:           21,
			RecordingPolicyID: 9,
			RetentionDays:     45,
		}},
	}
	uc := Usecase{
		Cameras:                 fakeCamerasRepo{cams: []camera.Camera{{ID: 21, DvrID: 10}}},
		RecordingSchedules:      repo,
		RecordingPolicyBindings: bindings,
	}

	item, err := uc.UpdateRecordingSchedule(context.Background(), requestcontext.RequestContext{UserID: 55}, 501, recordingschedulerepo.Params{
		DvrID:         10,
		CameraID:      21,
		ScheduleName:  "Custom",
		ProfileID:     0,
		RetentionDays: 21,
		Enabled:       true,
		StartTime:     "23:00:00",
		EndTime:       "05:00:00",
		DaysOfWeek:    []uint32{1, 2, 3},
		Status:        "active",
	})
	if err != nil {
		t.Fatalf("UpdateRecordingSchedule error: %v", err)
	}
	if len(bindings.deletes) != 1 || bindings.deletes[0].scopeKind != "camera" || bindings.deletes[0].scopeID != 21 {
		t.Fatalf("deletes=%+v", bindings.deletes)
	}
	if len(bindings.upserts) != 1 || bindings.upserts[0].ScopeKind != "recording_schedule" || bindings.upserts[0].ScopeID != 501 || bindings.upserts[0].RecordingPolicyID != 0 || bindings.upserts[0].RetentionDays != 21 {
		t.Fatalf("upserts=%+v", bindings.upserts)
	}
	if item.ProfileID != 0 || item.RetentionDays != 21 {
		t.Fatalf("item=%+v", item)
	}
}

func TestListRecordingSchedules_UsesEffectiveScheduleBindingRetention(t *testing.T) {
	repo := &recordingScheduleBatchRepoSpy{
		listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
			21: {{
				ID:            703,
				DvrID:         10,
				CameraID:      21,
				ScheduleName:  "Custom local",
				ProfileID:     0,
				RetentionDays: 0,
				Enabled:       true,
				StartTime:     "22:00:00",
				EndTime:       "06:00:00",
				DaysOfWeek:    []uint32{1, 2, 3, 4, 5, 6, 7},
				Status:        "active",
			}},
		},
		createErrByCamera: map[uint64]error{},
		updateErrByID:     map[uint64]error{},
	}
	bindings := &recordingPolicyBindingRepoSpy{
		items: []bindingentity.Binding{
			{
				ID:                91,
				ScopeKind:         "recording_schedule",
				ScopeID:           703,
				RecordingPolicyID: 0,
				RetentionDays:     22,
			},
			{
				ID:                92,
				ScopeKind:         "camera",
				ScopeID:           21,
				RecordingPolicyID: 12,
				RetentionDays:     75,
			},
		},
	}
	uc := Usecase{
		RecordingSchedules:      repo,
		RecordingPolicyBindings: bindings,
		RecordingPolicies: &fakeRecordingPoliciesRepo{items: []recordingprofile.Profile{{
			ID:            12,
			Name:          "Perfil camera",
			RetentionDays: 75,
		}}},
	}

	items, meta, err := uc.ListRecordingSchedules(context.Background(), requestcontext.RequestContext{}, recordingschedulerepo.ListFilter{
		CameraID: 21,
	}, pagination.Pagination{Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("ListRecordingSchedules error: %v", err)
	}
	if meta.Total != 1 || len(items) != 1 {
		t.Fatalf("meta=%+v items=%+v", meta, items)
	}
	if items[0].ProfileID != 0 || items[0].RetentionDays != 22 {
		t.Fatalf("items=%+v", items)
	}
}

func TestListRecordingSchedules_UsesEffectiveCameraBindingRetention(t *testing.T) {
	repo := &recordingScheduleBatchRepoSpy{
		listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
			21: {{
				ID:            701,
				DvrID:         10,
				CameraID:      21,
				ScheduleName:  "Turno noite",
				ProfileID:     9,
				RetentionDays: 0,
				Enabled:       true,
				StartTime:     "22:00:00",
				EndTime:       "06:00:00",
				DaysOfWeek:    []uint32{1, 2, 3, 4, 5, 6, 7},
				Status:        "active",
			}},
		},
		createErrByCamera: map[uint64]error{},
		updateErrByID:     map[uint64]error{},
	}
	bindings := &recordingPolicyBindingRepoSpy{
		items: []bindingentity.Binding{{
			ScopeKind:         "camera",
			ScopeID:           21,
			RecordingPolicyID: 11,
			RetentionDays:     0,
		}},
	}
	uc := Usecase{
		RecordingSchedules:      repo,
		RecordingPolicyBindings: bindings,
		RecordingPolicies: &fakeRecordingPoliciesRepo{items: []recordingprofile.Profile{{
			ID:            11,
			Name:          "Perfil central",
			RetentionDays: 60,
		}}},
	}

	items, meta, err := uc.ListRecordingSchedules(context.Background(), requestcontext.RequestContext{}, recordingschedulerepo.ListFilter{
		CameraID: 21,
	}, pagination.Pagination{Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("ListRecordingSchedules error: %v", err)
	}
	if meta.Total != 1 || len(items) != 1 {
		t.Fatalf("meta=%+v items=%+v", meta, items)
	}
	if items[0].ProfileID != 11 || items[0].RetentionDays != 60 {
		t.Fatalf("items=%+v", items)
	}
}

func TestListRecordingSchedules_UsesEffectiveGroupBindingRetention(t *testing.T) {
	repo := &recordingScheduleBatchRepoSpy{
		listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
			21: {{
				ID:            702,
				DvrID:         10,
				CameraID:      21,
				ScheduleName:  "Turno grupo",
				ProfileID:     0,
				RetentionDays: 0,
				Enabled:       true,
				StartTime:     "22:00:00",
				EndTime:       "06:00:00",
				DaysOfWeek:    []uint32{1, 2, 3, 4, 5, 6, 7},
				Status:        "active",
			}},
		},
		createErrByCamera: map[uint64]error{},
		updateErrByID:     map[uint64]error{},
	}
	bindings := &recordingPolicyBindingRepoSpy{
		items: []bindingentity.Binding{{
			ID:                90,
			ScopeKind:         "camera_group",
			ScopeID:           7,
			RecordingPolicyID: 12,
			RetentionDays:     0,
		}},
	}
	uc := Usecase{
		CameraGroups:            &cameraGroupBindingRepoSpy{items: []cameragroupentity.CameraGroup{{ID: 7, DvrID: 10, CameraIDs: []uint64{21}}}},
		RecordingSchedules:      repo,
		RecordingPolicyBindings: bindings,
		RecordingPolicies: &fakeRecordingPoliciesRepo{items: []recordingprofile.Profile{{
			ID:            12,
			Name:          "Perfil grupo",
			RetentionDays: 75,
		}}},
	}

	items, meta, err := uc.ListRecordingSchedules(context.Background(), requestcontext.RequestContext{}, recordingschedulerepo.ListFilter{
		CameraID: 21,
	}, pagination.Pagination{Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("ListRecordingSchedules error: %v", err)
	}
	if meta.Total != 1 || len(items) != 1 {
		t.Fatalf("meta=%+v items=%+v", meta, items)
	}
	if items[0].ProfileID != 12 || items[0].RetentionDays != 75 {
		t.Fatalf("items=%+v", items)
	}
}

func TestDeleteRecordingSchedule_ReconcilesCameraBindingFromRemainingSchedules(t *testing.T) {
	repo := &recordingScheduleBatchRepoSpy{
		listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
			21: {
				{
					ID:            701,
					DvrID:         10,
					CameraID:      21,
					ScheduleName:  "Perfil antigo",
					ProfileID:     9,
					RetentionDays: 0,
					Status:        "active",
				},
				{
					ID:            702,
					DvrID:         10,
					CameraID:      21,
					ScheduleName:  "Perfil novo",
					ProfileID:     11,
					RetentionDays: 0,
					Status:        "active",
				},
			},
		},
		createErrByCamera: map[uint64]error{},
		updateErrByID:     map[uint64]error{},
	}
	bindings := &recordingPolicyBindingRepoSpy{
		items: []bindingentity.Binding{{
			ScopeKind:         "camera",
			ScopeID:           21,
			RecordingPolicyID: 9,
			RetentionDays:     30,
		}},
	}
	uc := Usecase{
		RecordingSchedules:      repo,
		RecordingPolicyBindings: bindings,
		RecordingPolicies: &fakeRecordingPoliciesRepo{items: []recordingprofile.Profile{{
			ID:            11,
			Name:          "Perfil novo",
			RetentionDays: 60,
		}}},
	}

	deleted, err := uc.DeleteRecordingSchedule(context.Background(), requestcontext.RequestContext{UserID: 55}, 701)
	if err != nil {
		t.Fatalf("DeleteRecordingSchedule error: %v", err)
	}
	if !deleted {
		t.Fatal("expected deleted=true")
	}
	if len(bindings.deletes) != 1 || bindings.deletes[0].scopeKind != "recording_schedule" || bindings.deletes[0].scopeID != 701 {
		t.Fatalf("deletes=%+v", bindings.deletes)
	}
	if len(bindings.upserts) != 1 || bindings.upserts[0].ScopeKind != "camera" || bindings.upserts[0].ScopeID != 21 || bindings.upserts[0].RecordingPolicyID != 11 || bindings.upserts[0].RetentionDays != 60 {
		t.Fatalf("upserts=%+v", bindings.upserts)
	}
}

func TestDeleteRecordingSchedule_RemovesCameraBindingWhenNoProfileRemains(t *testing.T) {
	repo := &recordingScheduleBatchRepoSpy{
		listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
			21: {{
				ID:            701,
				DvrID:         10,
				CameraID:      21,
				ScheduleName:  "Perfil antigo",
				ProfileID:     9,
				RetentionDays: 0,
				Status:        "active",
			}},
		},
		createErrByCamera: map[uint64]error{},
		updateErrByID:     map[uint64]error{},
	}
	bindings := &recordingPolicyBindingRepoSpy{
		items: []bindingentity.Binding{{
			ScopeKind:         "camera",
			ScopeID:           21,
			RecordingPolicyID: 9,
			RetentionDays:     30,
		}},
	}
	uc := Usecase{
		RecordingSchedules:      repo,
		RecordingPolicyBindings: bindings,
	}

	deleted, err := uc.DeleteRecordingSchedule(context.Background(), requestcontext.RequestContext{UserID: 55}, 701)
	if err != nil {
		t.Fatalf("DeleteRecordingSchedule error: %v", err)
	}
	if !deleted {
		t.Fatal("expected deleted=true")
	}
	if len(bindings.deletes) != 2 || bindings.deletes[0].scopeKind != "recording_schedule" || bindings.deletes[0].scopeID != 701 || bindings.deletes[1].scopeKind != "camera" || bindings.deletes[1].scopeID != 21 {
		t.Fatalf("deletes=%+v", bindings.deletes)
	}
}
