package vmsops

import (
	"context"
	"testing"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	bindingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy_binding"
	recordingprofile "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_profile"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
)

func TestListCameraGroups_EnrichesExplicitProfileBinding(t *testing.T) {
	profiles := []recordingprofile.Profile{{
		ID:            30,
		Name:          "Perfil expediente",
		Enabled:       true,
		Status:        "active",
		RetentionDays: 45,
		StartTime:     "08:00:00",
		EndTime:       "18:00:00",
		DaysOfWeek:    []uint32{1, 2, 3, 4, 5},
		CreatedAt:     time.Date(2026, 3, 31, 15, 0, 0, 0, time.UTC),
		UpdatedAt:     time.Date(2026, 3, 31, 15, 5, 0, 0, time.UTC),
	}}

	u := Usecase{
		CameraGroups: cameraGroupListRepoStub{
			items: []cameragroupentity.CameraGroup{{
				ID:        7,
				Name:      "Portaria Norte",
				DvrID:     10,
				CameraIDs: []uint64{21, 22},
			}},
		},
		RecordingSchedules: &recordingScheduleBatchRepoSpy{
			listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
				21: {{
					ID:           301,
					CameraID:     21,
					ScheduleName: "Perfil expediente",
					ProfileID:    30,
					Enabled:      true,
					Status:       "active",
					StartTime:    "08:00:00",
					EndTime:      "18:00:00",
					DaysOfWeek:   []uint32{1, 2, 3, 4, 5},
				}},
				22: {{
					ID:           302,
					CameraID:     22,
					ScheduleName: "Perfil expediente",
					ProfileID:    30,
					Enabled:      true,
					Status:       "active",
					StartTime:    "08:00:00",
					EndTime:      "18:00:00",
					DaysOfWeek:   []uint32{1, 2, 3, 4, 5},
				}},
			},
		},
		RecordingPolicies: &fakeRecordingPoliciesRepo{items: profiles},
	}

	items, err := u.ListCameraGroups(context.Background(), requestcontext.RequestContext{UserID: 1})
	if err != nil {
		t.Fatalf("ListCameraGroups error: %v", err)
	}
	if len(items) != 1 || items[0].RecordingPolicySummary == nil {
		t.Fatalf("items=%+v", items)
	}

	summary := items[0].RecordingPolicySummary
	if summary.Kind != "profile_full" {
		t.Fatalf("summary=%+v", summary)
	}
	if summary.ProfileID != 30 || summary.ProfileName != "Perfil expediente" {
		t.Fatalf("summary=%+v", summary)
	}
	if summary.MatchedCameras != 2 || summary.TotalCameras != 2 {
		t.Fatalf("summary=%+v", summary)
	}
	if summary.RetentionDays != 45 {
		t.Fatalf("summary=%+v", summary)
	}
}

func TestListCameraGroups_EnrichesCustomScheduleSummary(t *testing.T) {
	u := Usecase{
		CameraGroups: cameraGroupListRepoStub{
			items: []cameragroupentity.CameraGroup{{
				ID:        9,
				Name:      "Perímetro",
				DvrID:     12,
				CameraIDs: []uint64{31, 32},
			}},
		},
		RecordingSchedules: &recordingScheduleBatchRepoSpy{
			listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
				31: {{
					ID:           401,
					CameraID:     31,
					ScheduleName: "Turno noite",
					Enabled:      true,
					Status:       "active",
					StartTime:    "18:00:00",
					EndTime:      "06:00:00",
					DaysOfWeek:   []uint32{1, 2, 3, 4, 5, 6, 7},
				}},
				32: {{
					ID:           402,
					CameraID:     32,
					ScheduleName: "Turno noite",
					Enabled:      true,
					Status:       "active",
					StartTime:    "18:00:00",
					EndTime:      "06:00:00",
					DaysOfWeek:   []uint32{1, 2, 3, 4, 5, 6, 7},
				}},
			},
		},
		RecordingPolicies: &fakeRecordingPoliciesRepo{items: []recordingprofile.Profile{}},
	}

	items, err := u.ListCameraGroups(context.Background(), requestcontext.RequestContext{UserID: 1})
	if err != nil {
		t.Fatalf("ListCameraGroups error: %v", err)
	}
	if len(items) != 1 || items[0].RecordingPolicySummary == nil {
		t.Fatalf("items=%+v", items)
	}

	summary := items[0].RecordingPolicySummary
	if summary.Kind != "custom" {
		t.Fatalf("summary=%+v", summary)
	}
	if summary.ScheduleName != "Turno noite" {
		t.Fatalf("summary=%+v", summary)
	}
	if summary.MatchedCameras != 2 || summary.TotalCameras != 2 {
		t.Fatalf("summary=%+v", summary)
	}
	if summary.RetentionDays != 0 {
		t.Fatalf("summary=%+v", summary)
	}
}

func TestListCameraGroups_PrefersExplicitPolicyBindingRepository(t *testing.T) {
	profiles := []recordingprofile.Profile{{
		ID:            40,
		Name:          "Perfil persistido",
		Enabled:       true,
		Status:        "active",
		RetentionDays: 60,
		StartTime:     "07:00:00",
		EndTime:       "19:00:00",
		DaysOfWeek:    []uint32{1, 2, 3, 4, 5},
	}}

	u := Usecase{
		CameraGroups: cameraGroupListRepoStub{
			items: []cameragroupentity.CameraGroup{{
				ID:        11,
				Name:      "Perfil por binding",
				DvrID:     10,
				CameraIDs: []uint64{51, 52},
			}},
		},
		RecordingPolicyBindings: &recordingPolicyBindingRepoSpy{
			items: []bindingentity.Binding{{
				ScopeKind:         bindingentity.ScopeCameraGroup,
				ScopeID:           11,
				RecordingPolicyID: 40,
				RetentionDays:     15,
			}},
		},
		RecordingSchedules: &recordingScheduleBatchRepoSpy{
			listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
				51: {{ID: 1, CameraID: 51, ProfileID: 40, ScheduleName: "Perfil persistido"}},
				52: {{ID: 2, CameraID: 52, ProfileID: 40, ScheduleName: "Perfil persistido"}},
			},
		},
		RecordingPolicies: &fakeRecordingPoliciesRepo{items: profiles},
	}

	items, err := u.ListCameraGroups(context.Background(), requestcontext.RequestContext{UserID: 1})
	if err != nil {
		t.Fatalf("ListCameraGroups error: %v", err)
	}
	summary := items[0].RecordingPolicySummary
	if summary == nil || summary.ProfileID != 40 || summary.RetentionDays != 15 || summary.Kind != "profile_full" {
		t.Fatalf("summary=%+v", summary)
	}
}

func TestListCameraGroups_UsesCustomBindingRetentionWithoutLegacyColumns(t *testing.T) {
	u := Usecase{
		CameraGroups: cameraGroupListRepoStub{
			items: []cameragroupentity.CameraGroup{{
				ID:        13,
				Name:      "Custom por binding",
				DvrID:     10,
				CameraIDs: []uint64{61, 62},
			}},
		},
		RecordingPolicyBindings: &recordingPolicyBindingRepoSpy{
			items: []bindingentity.Binding{{
				ScopeKind:         bindingentity.ScopeCameraGroup,
				ScopeID:           13,
				RecordingPolicyID: 0,
				RetentionDays:     21,
			}},
		},
		RecordingSchedules: &recordingScheduleBatchRepoSpy{
			listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
				61: {{
					ID:            601,
					CameraID:      61,
					ScheduleName:  "Turno noite",
					RetentionDays: 0,
					Enabled:       true,
					Status:        "active",
					StartTime:     "18:00:00",
					EndTime:       "06:00:00",
					DaysOfWeek:    []uint32{1, 2, 3, 4, 5, 6, 7},
				}},
				62: {{
					ID:            602,
					CameraID:      62,
					ScheduleName:  "Turno noite",
					RetentionDays: 0,
					Enabled:       true,
					Status:        "active",
					StartTime:     "18:00:00",
					EndTime:       "06:00:00",
					DaysOfWeek:    []uint32{1, 2, 3, 4, 5, 6, 7},
				}},
			},
		},
		RecordingPolicies: &fakeRecordingPoliciesRepo{items: []recordingprofile.Profile{}},
	}

	items, err := u.ListCameraGroups(context.Background(), requestcontext.RequestContext{UserID: 1})
	if err != nil {
		t.Fatalf("ListCameraGroups error: %v", err)
	}
	summary := items[0].RecordingPolicySummary
	if summary == nil || summary.Kind != "custom" || summary.RetentionDays != 21 || summary.ScheduleName != "Turno noite" {
		t.Fatalf("summary=%+v", summary)
	}
	if items[0].RecordingProfileID != 0 || items[0].RecordingRetentionDays != 0 {
		t.Fatalf("item=%+v", items[0])
	}
}
