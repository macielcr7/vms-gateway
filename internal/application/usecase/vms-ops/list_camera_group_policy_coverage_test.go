package vmsops

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	bindingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy_binding"
	recordingprofile "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_profile"
	recordingscheduleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_schedule"
)

func TestListCameraGroupPolicyCoverage_PrefersExplicitBindings(t *testing.T) {
	uc := Usecase{
		CameraGroups: &cameraGroupBindingRepoSpy{
			items: []cameragroupentity.CameraGroup{{
				ID:        7,
				Name:      "Portaria Norte",
				DvrID:     10,
				CameraIDs: []uint64{21, 22},
			}},
		},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{
			{ID: 21, DvrID: 10, Channel: 1, Name: "Cam Norte 1", Status: "active"},
			{ID: 22, DvrID: 10, Channel: 2, Name: "Cam Norte 2", Status: "active"},
		}},
		RecordingPolicies: &fakeRecordingPoliciesRepo{
			items: []recordingprofile.Profile{
				{
					ID:            30,
					Name:          "Perfil expediente",
					Enabled:       true,
					Status:        "active",
					RetentionDays: 30,
					StartTime:     "08:00:00",
					EndTime:       "18:00:00",
					DaysOfWeek:    []uint32{1, 2, 3, 4, 5},
				},
				{
					ID:            40,
					Name:          "Perfil crítico",
					Enabled:       true,
					Status:        "active",
					RetentionDays: 90,
					StartTime:     "00:00:00",
					EndTime:       "23:59:59",
					DaysOfWeek:    []uint32{1, 2, 3, 4, 5, 6, 7},
				},
			},
		},
		RecordingPolicyBindings: &recordingPolicyBindingRepoSpy{
			items: []bindingentity.Binding{
				{
					ScopeKind:         bindingentity.ScopeCameraGroup,
					ScopeID:           7,
					RecordingPolicyID: 30,
					RetentionDays:     30,
				},
				{
					ScopeKind:         bindingentity.ScopeCamera,
					ScopeID:           21,
					RecordingPolicyID: 40,
					RetentionDays:     90,
				},
			},
		},
		RecordingSchedules: &recordingScheduleBatchRepoSpy{
			listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
				21: {{
					ID:            301,
					CameraID:      21,
					ScheduleName:  "Perfil expediente",
					ProfileID:     30,
					RetentionDays: 30,
					Enabled:       true,
					Status:        "active",
				}},
				22: {{
					ID:            302,
					CameraID:      22,
					ScheduleName:  "Perfil expediente",
					ProfileID:     30,
					RetentionDays: 30,
					Enabled:       true,
					Status:        "active",
				}},
			},
		},
	}

	rows, err := uc.ListCameraGroupPolicyCoverage(context.Background(), requestcontext.RequestContext{UserID: 1}, 7)
	if err != nil {
		t.Fatalf("ListCameraGroupPolicyCoverage error: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows=%+v", rows)
	}

	if rows[0].CameraID != 21 || rows[0].PolicyKind != "profile_explicit" || rows[0].PolicySource != "camera_binding" || rows[0].ProfileID != 40 || rows[0].RetentionDays != 90 {
		t.Fatalf("row[0]=%+v", rows[0])
	}
	if rows[1].CameraID != 22 || rows[1].PolicyKind != "profile_explicit" || rows[1].PolicySource != "group_binding" || rows[1].ProfileID != 30 || rows[1].RetentionDays != 30 {
		t.Fatalf("row[1]=%+v", rows[1])
	}
}

func TestListCameraGroupPolicyCoverage_UsesGroupBindingRetentionForCustomSchedule(t *testing.T) {
	uc := Usecase{
		CameraGroups: &cameraGroupBindingRepoSpy{
			items: []cameragroupentity.CameraGroup{{
				ID:        9,
				Name:      "Perímetro",
				DvrID:     10,
				CameraIDs: []uint64{31},
			}},
		},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{
			{ID: 31, DvrID: 10, Channel: 1, Name: "Cam Perímetro 1", Status: "active"},
		}},
		RecordingPolicies: &fakeRecordingPoliciesRepo{items: []recordingprofile.Profile{}},
		RecordingPolicyBindings: &recordingPolicyBindingRepoSpy{
			items: []bindingentity.Binding{{
				ScopeKind:         bindingentity.ScopeCameraGroup,
				ScopeID:           9,
				RecordingPolicyID: 0,
				RetentionDays:     21,
			}},
		},
		RecordingSchedules: &recordingScheduleBatchRepoSpy{
			listByCameraID: map[uint64][]recordingscheduleentity.RecordingSchedule{
				31: {{
					ID:            401,
					CameraID:      31,
					ScheduleName:  "Turno noite",
					RetentionDays: 0,
					Enabled:       true,
					Status:        "active",
				}},
			},
		},
	}

	rows, err := uc.ListCameraGroupPolicyCoverage(context.Background(), requestcontext.RequestContext{UserID: 1}, 9)
	if err != nil {
		t.Fatalf("ListCameraGroupPolicyCoverage error: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows=%+v", rows)
	}
	if rows[0].PolicyKind != "custom" || rows[0].PolicySource != "schedule_custom" || rows[0].RetentionDays != 21 {
		t.Fatalf("row=%+v", rows[0])
	}
}

func TestListCameraGroupPolicyCoverage_Unavailable(t *testing.T) {
	_, err := (Usecase{}).ListCameraGroupPolicyCoverage(context.Background(), requestcontext.RequestContext{}, 7)
	if err != interfaces.ErrUnavailable {
		t.Fatalf("err=%v", err)
	}
}
