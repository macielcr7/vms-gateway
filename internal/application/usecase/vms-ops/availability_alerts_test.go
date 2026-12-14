package vmsops

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
)

type availabilityAlertRepoSpy struct {
	inputs []alertrepo.UpsertInput
}

func (s *availabilityAlertRepoSpy) UpsertAlert(_ context.Context, _ requestcontext.RequestContext, input alertrepo.UpsertInput) (alertentity.Alert, bool, error) {
	s.inputs = append(s.inputs, input)
	return alertentity.Alert{ID: uint64(len(s.inputs))}, false, nil
}

func (*availabilityAlertRepoSpy) ListAlerts(context.Context, requestcontext.RequestContext, alertrepo.ListFilter) ([]alertentity.Alert, error) {
	panic("not used")
}

func (*availabilityAlertRepoSpy) AcknowledgeAlert(context.Context, requestcontext.RequestContext, uint64, *uint64) (alertentity.Alert, bool, error) {
	panic("not used")
}

func (*availabilityAlertRepoSpy) ResolveAlert(context.Context, requestcontext.RequestContext, uint64) (alertentity.Alert, bool, error) {
	panic("not used")
}

func TestStartStreams_SkipsWhenDvrOfflineAndEmitsAlert(t *testing.T) {
	alerts := &availabilityAlertRepoSpy{}
	engineCalled := false
	u := Usecase{
		Dvrs:    fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, IPAddress: "127.0.0.1", Status: dvr.DvrStatusOffline}},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Status: camera.CameraStatusActive, StreamingEnabled: true}}},
		Alerts:  alerts,
		Engine: liveEngineSpy{startLiveFn: func(_ context.Context, _ requestcontext.RequestContext, _ interfaces.StartLiveInput) (bool, string, string, error) {
			engineCalled = true
			return true, "", "camera-1-10", nil
		}},
		LiveStreamSessions:          liveStreamSessionRepoSpy{},
		PerCameraTimeout:            time.Second,
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.StartStreams(context.Background(), requestcontext.RequestContext{}, 1, []uint64{10})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if engineCalled {
		t.Fatalf("did not expect engine.StartLive")
	}
	if got := out[10]; got.Status != "skipped" || got.Message != "dvr_offline" {
		t.Fatalf("unexpected result: %+v", got)
	}
	if len(alerts.inputs) != 1 {
		t.Fatalf("alerts=%d want 1", len(alerts.inputs))
	}
	if alerts.inputs[0].AlertType != "DVR_OFFLINE" {
		t.Fatalf("alert_type=%q", alerts.inputs[0].AlertType)
	}
}

func TestStartRecordings_SkipsOfflineCameraAndEmitsAlert(t *testing.T) {
	alerts := &availabilityAlertRepoSpy{}
	u := Usecase{
		Dvrs:             fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, IPAddress: "127.0.0.1", Status: dvr.DvrStatusActive}},
		Cameras:          fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Status: camera.CameraStatusOffline, RecordingEnabled: true}}},
		Alerts:           alerts,
		Recordings:       panicRecordingsRepo{},
		Engine:           panicEnginePort{},
		PerCameraTimeout: time.Second,
		GlobalTimeout:    time.Second,
	}

	out, err := u.StartRecordings(context.Background(), requestcontext.RequestContext{}, 1, 7, []StartRecordingsItem{{
		CameraID: 10,
		Seconds:  30,
	}}, time.Now().UTC())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got := out[10]; got.Status != "skipped" || got.Message != "camera_offline" {
		t.Fatalf("unexpected result: %+v", got)
	}
	if len(alerts.inputs) != 1 {
		t.Fatalf("alerts=%d want 1", len(alerts.inputs))
	}
	if alerts.inputs[0].AlertType != "CAMERA_OFFLINE" {
		t.Fatalf("alert_type=%q", alerts.inputs[0].AlertType)
	}
}

type panicRecordingsRepo struct{}

func (panicRecordingsRepo) ListRecordings(context.Context, requestcontext.RequestContext, pagination.Pagination, recordingrepo.ListFilter) ([]recordingentity.Recording, pagination.Meta, error) {
	panic("not used")
}

func (panicRecordingsRepo) CreateRecording(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, recordingentity.RecordingType, time.Time, time.Time, uint32, string) (recordingentity.Recording, error) {
	panic("not used")
}

func (panicRecordingsRepo) GetRecording(context.Context, requestcontext.RequestContext, uint64) (recordingentity.Recording, error) {
	panic("not used")
}

func (panicRecordingsRepo) UpdateRecordingStatus(context.Context, requestcontext.RequestContext, uint64, string, string, string, *uint64) error {
	panic("not used")
}

func (panicRecordingsRepo) SetReplacementRecording(context.Context, requestcontext.RequestContext, uint64, uint64) error {
	panic("not used")
}

func (panicRecordingsRepo) SetRootRecording(context.Context, requestcontext.RequestContext, uint64, uint64) error {
	panic("not used")
}
