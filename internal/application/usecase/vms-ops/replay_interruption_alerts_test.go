package vmsops

import (
	"context"
	"testing"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	replaysessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
)

func TestEmitReplayInterruptedAlert_UpsertsAlert(t *testing.T) {
	alerts := &availabilityAlertRepoSpy{}
	u := Usecase{Alerts: alerts}

	u.emitReplayInterruptedAlert(
		context.Background(),
		requestcontext.RequestContext{},
		91,
		&replaysessionentity.ReplaySession{ID: 91, DvrID: 10, CameraID: 22},
	)

	if len(alerts.inputs) != 3 {
		t.Fatalf("alerts=%d", len(alerts.inputs))
	}
	if alerts.inputs[0].AlertType != "REPLAY_INTERRUPTED" {
		t.Fatalf("alert_type=%q", alerts.inputs[0].AlertType)
	}
	if alerts.inputs[0].ResourceID == nil || *alerts.inputs[0].ResourceID != 91 {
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
	if alerts.inputs[2].ResourceID == nil || *alerts.inputs[2].ResourceID != 22 {
		t.Fatalf("camera resource_id=%v", alerts.inputs[2].ResourceID)
	}
}

func TestEmitReplayInterruptedAlert_IgnoresZeroID(t *testing.T) {
	alerts := &availabilityAlertRepoSpy{}
	u := Usecase{Alerts: alerts}

	u.emitReplayInterruptedAlert(context.Background(), requestcontext.RequestContext{}, 0, nil)

	if len(alerts.inputs) != 0 {
		t.Fatalf("alerts=%d", len(alerts.inputs))
	}
}
