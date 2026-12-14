package vmsops

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
)

func TestRecoverRecording_Unavailable(t *testing.T) {
	_, err := (Usecase{}).RecoverRecording(context.Background(), requestcontext.RequestContext{}, 1)
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestRecoverRecording_Success(t *testing.T) {
	now := time.Date(2026, 3, 12, 16, 0, 0, 0, time.UTC)
	repo := &recordingStatusRepoSpy{
		recordings: map[uint64]recordingentity.Recording{
			77: {
				ID:              77,
				DvrID:           10,
				CameraID:        20,
				UserID:          30,
				EndTime:         now.Add(3 * time.Minute),
				RecordingType:   recordingentity.RecordingTypeManual,
				Status:          terminalStatusFailed,
				StatusMessage:   "recording_aborted_after_dvr_lease_loss_owned_by_other",
				RootRecordingID: 77,
			},
		},
		createResp: recordingentity.Recording{ID: 88, FilePath: "media/recordings/recovery-88.dav", StartTime: now, DurationSeconds: 180},
	}
	engine := &recordingEngineSpy{accepted: true}
	u := Usecase{
		Dvrs:             fakeDvrsRepo{dvr: dvr.Dvr{ID: 10, Status: dvr.DvrStatusActive}},
		Cameras:          fakeCamerasRepo{cams: []camera.Camera{{ID: 20, DvrID: 10, Channel: 4, StreamType: camera.StreamTypeMain, Status: camera.CameraStatusActive, RecordingEnabled: true}}},
		Recordings:       repo,
		Engine:           engine,
		Now:              func() time.Time { return now },
		GlobalTimeout:    time.Second,
		PerCameraTimeout: time.Second,
	}

	out, err := u.RecoverRecording(context.Background(), requestcontext.RequestContext{}, 77)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !out.Recovered {
		t.Fatalf("expected recovered")
	}
	if out.Message != "recovered" {
		t.Fatalf("message=%q", out.Message)
	}
	if out.Recording.ID != 88 {
		t.Fatalf("replacement id=%d", out.Recording.ID)
	}
	if len(repo.createCalls) != 1 {
		t.Fatalf("createCalls=%d want 1", len(repo.createCalls))
	}
	if repo.createCalls[0].durationSeconds != 180 {
		t.Fatalf("durationSeconds=%d want 180", repo.createCalls[0].durationSeconds)
	}
	if len(repo.linkCalls) != 1 || repo.linkCalls[0].replacementRecordingID != 88 {
		t.Fatalf("linkCalls=%+v", repo.linkCalls)
	}
	if out.Recording.RootRecordingID != 77 || len(repo.rootCalls) != 0 {
		t.Fatalf("reserved root=%d, separate root writes=%+v", out.Recording.RootRecordingID, repo.rootCalls)
	}
	if engine.startRecordCalls != 1 {
		t.Fatalf("startRecordCalls=%d want 1", engine.startRecordCalls)
	}
}

func TestRecoverRecording_AlreadyRecoveredReturnsReplacement(t *testing.T) {
	repo := &recordingStatusRepoSpy{
		recordings: map[uint64]recordingentity.Recording{
			77: {
				ID:                     77,
				DvrID:                  10,
				CameraID:               20,
				UserID:                 30,
				Status:                 terminalStatusFailed,
				StatusMessage:          "recording_aborted_after_dvr_lease_loss_owned_by_other",
				ReplacementRecordingID: 88,
				RootRecordingID:        77,
			},
			88: {
				ID:              88,
				DvrID:           10,
				CameraID:        20,
				UserID:          30,
				Status:          "processing",
				RootRecordingID: 77,
			},
		},
	}
	u := Usecase{
		Dvrs:             fakeDvrsRepo{dvr: dvr.Dvr{ID: 10, Status: dvr.DvrStatusActive}},
		Cameras:          fakeCamerasRepo{cams: []camera.Camera{{ID: 20, DvrID: 10, Status: camera.CameraStatusActive, RecordingEnabled: true}}},
		Recordings:       repo,
		Engine:           &recordingEngineSpy{accepted: true},
		GlobalTimeout:    time.Second,
		PerCameraTimeout: time.Second,
	}

	out, err := u.RecoverRecording(context.Background(), requestcontext.RequestContext{}, 77)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if out.Recovered {
		t.Fatalf("expected not recovered")
	}
	if out.Message != "already_recovered" {
		t.Fatalf("message=%q", out.Message)
	}
	if out.Recording.ID != 88 {
		t.Fatalf("replacement id=%d", out.Recording.ID)
	}
	if len(repo.createCalls) != 0 {
		t.Fatalf("createCalls=%d want 0", len(repo.createCalls))
	}
}

func TestRecoverRecording_NotRecoverable(t *testing.T) {
	repo := &recordingStatusRepoSpy{
		recordings: map[uint64]recordingentity.Recording{
			77: {
				ID:            77,
				DvrID:         10,
				CameraID:      20,
				UserID:        30,
				Status:        terminalStatusFailed,
				StatusMessage: "recording_stopped_without_data",
				EndTime:       time.Date(2026, 3, 12, 16, 5, 0, 0, time.UTC),
			},
		},
	}
	u := Usecase{
		Dvrs:             fakeDvrsRepo{dvr: dvr.Dvr{ID: 10, Status: dvr.DvrStatusActive}},
		Cameras:          fakeCamerasRepo{cams: []camera.Camera{{ID: 20, DvrID: 10, Status: camera.CameraStatusActive, RecordingEnabled: true}}},
		Recordings:       repo,
		Engine:           &recordingEngineSpy{accepted: true},
		GlobalTimeout:    time.Second,
		PerCameraTimeout: time.Second,
	}

	out, err := u.RecoverRecording(context.Background(), requestcontext.RequestContext{}, 77)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if out.Recovered {
		t.Fatalf("expected not recovered")
	}
	if out.Message != "not_recoverable" {
		t.Fatalf("message=%q", out.Message)
	}
	if len(repo.createCalls) != 0 {
		t.Fatalf("createCalls=%d want 0", len(repo.createCalls))
	}
}

func TestRecoverRecording_AlreadyCompleted(t *testing.T) {
	repo := &recordingStatusRepoSpy{
		recordings: map[uint64]recordingentity.Recording{
			77: {
				ID:            77,
				DvrID:         10,
				CameraID:      20,
				UserID:        30,
				Status:        terminalStatusCompleted,
				StatusMessage: "",
				EndTime:       time.Date(2026, 3, 12, 16, 5, 0, 0, time.UTC),
			},
		},
	}
	u := Usecase{
		Dvrs:             fakeDvrsRepo{dvr: dvr.Dvr{ID: 10, Status: dvr.DvrStatusActive}},
		Cameras:          fakeCamerasRepo{cams: []camera.Camera{{ID: 20, DvrID: 10, Status: camera.CameraStatusActive, RecordingEnabled: true}}},
		Recordings:       repo,
		Engine:           &recordingEngineSpy{accepted: true},
		GlobalTimeout:    time.Second,
		PerCameraTimeout: time.Second,
	}

	out, err := u.RecoverRecording(context.Background(), requestcontext.RequestContext{}, 77)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if out.Recovered {
		t.Fatalf("expected not recovered")
	}
	if out.Message != "already_completed" {
		t.Fatalf("message=%q", out.Message)
	}
	if len(repo.createCalls) != 0 {
		t.Fatalf("createCalls=%d want 0", len(repo.createCalls))
	}
}
