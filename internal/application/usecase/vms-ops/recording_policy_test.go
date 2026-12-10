package vmsops

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingpolicy "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy"
)

type fakeRecordingPolicyConfigRepo struct {
	values map[string]string
	err    error
}

func (f *fakeRecordingPolicyConfigRepo) GetValue(_ context.Context, _ requestcontext.RequestContext, key string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.values[key], nil
}

func (f *fakeRecordingPolicyConfigRepo) SetValue(_ context.Context, _ requestcontext.RequestContext, key string, value string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if f.values == nil {
		f.values = map[string]string{}
	}
	f.values[key] = value
	return value, nil
}

func TestRecordingPolicy_GetUnavailableWhenNilRepo(t *testing.T) {
	uc := Usecase{}
	_, err := uc.GetRecordingPolicy(context.Background(), requestcontext.RequestContext{})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestRecordingPolicy_GetDefaultsToThirtyDays(t *testing.T) {
	uc := Usecase{Configs: &fakeRecordingPolicyConfigRepo{values: map[string]string{}}}

	got, err := uc.GetRecordingPolicy(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("GetRecordingPolicy error: %v", err)
	}
	if got.RetentionDays != recordingpolicy.DefaultRetentionDays {
		t.Fatalf("RetentionDays=%d want %d", got.RetentionDays, recordingpolicy.DefaultRetentionDays)
	}
}

func TestRecordingPolicy_UpdateStoresValue(t *testing.T) {
	repo := &fakeRecordingPolicyConfigRepo{values: map[string]string{}}
	logs := &activityLogRepoSpy{}
	uc := Usecase{Configs: repo, ActivityLogs: logs}

	got, err := uc.UpdateRecordingPolicy(context.Background(), requestcontext.RequestContext{UserID: 33}, recordingpolicy.Config{RetentionDays: 90})
	if err != nil {
		t.Fatalf("UpdateRecordingPolicy error: %v", err)
	}
	if got.RetentionDays != 90 {
		t.Fatalf("RetentionDays=%d want 90", got.RetentionDays)
	}
	if stored := repo.values[recordingRetentionDaysKey]; stored != "90" {
		t.Fatalf("stored value=%q want 90", stored)
	}
	if len(logs.inputs) != 1 {
		t.Fatalf("audit logs=%d", len(logs.inputs))
	}
	if logs.inputs[0].Action != auditActionRecordingPolicyUpdated {
		t.Fatalf("action=%s", logs.inputs[0].Action)
	}
	if logs.inputs[0].ResourceType != "recording_policy" {
		t.Fatalf("resource_type=%s", logs.inputs[0].ResourceType)
	}
	var details map[string]any
	if err := json.Unmarshal([]byte(logs.inputs[0].DetailsJSON), &details); err != nil {
		t.Fatalf("invalid details_json: %v", err)
	}
	if details["retention_days"] != float64(90) {
		t.Fatalf("details=%+v", details)
	}
}
