package vmsops

import (
	"context"
	"testing"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
)

func TestEmitRecordingInterruptedAlert_UpsertsForFailover(t *testing.T) {
	alerts := &availabilityAlertRepoSpy{}
	u := Usecase{Alerts: alerts}

	u.emitRecordingInterruptedAlert(
		context.Background(),
		requestcontext.RequestContext{},
		77,
		"recording_aborted_after_dvr_lease_loss_owned_by_other",
		&recordingentity.Recording{ID: 77, DvrID: 10, CameraID: 21},
	)

	if len(alerts.inputs) != 3 {
		t.Fatalf("alerts=%d", len(alerts.inputs))
	}
	if alerts.inputs[0].AlertType != "RECORDING_INTERRUPTED" {
		t.Fatalf("alert_type=%q", alerts.inputs[0].AlertType)
	}
	if alerts.inputs[0].ResourceID == nil || *alerts.inputs[0].ResourceID != 77 {
		t.Fatalf("resource_id=%v", alerts.inputs[0].ResourceID)
	}
	if alerts.inputs[1].ResourceType == nil || *alerts.inputs[1].ResourceType != "dvr" {
		t.Fatalf("dvr resource_type=%v", alerts.inputs[1].ResourceType)
	}
	if alerts.inputs[1].ResourceID == nil || *alerts.inputs[1].ResourceID != 10 {
		t.Fatalf("dvr resource_id=%v", alerts.inputs[1].ResourceID)
	}
	if alerts.inputs[2].ResourceType == nil || *alerts.inputs[2].ResourceType != "camera" {
		t.Fatalf("camera resource_type=%v", alerts.inputs[2].ResourceType)
	}
	if alerts.inputs[2].ResourceID == nil || *alerts.inputs[2].ResourceID != 21 {
		t.Fatalf("camera resource_id=%v", alerts.inputs[2].ResourceID)
	}
}

func TestEmitRecordingInterruptedAlert_IgnoresNonFailoverMessage(t *testing.T) {
	alerts := &availabilityAlertRepoSpy{}
	u := Usecase{Alerts: alerts}

	u.emitRecordingInterruptedAlert(context.Background(), requestcontext.RequestContext{}, 77, "recording_stopped_without_data", nil)

	if len(alerts.inputs) != 0 {
		t.Fatalf("alerts=%d", len(alerts.inputs))
	}
}
