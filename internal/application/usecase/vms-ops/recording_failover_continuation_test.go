package vmsops

import (
	"context"
	"testing"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
)

func TestContinueInterruptedRecording_InvalidRecording(t *testing.T) {
	u := Usecase{
		Dvrs:       fakeDvrsRepo{},
		Cameras:    fakeCamerasRepo{},
		Recordings: &recordingStatusRepoSpy{},
		Engine:     &recordingEngineSpy{},
	}

	_, recovered, message := u.continueInterruptedRecording(context.Background(), requestcontext.RequestContext{}, interruptedRecordingContinuationInput{
		Original: recordingentity.Recording{ID: 77},
	})
	if recovered {
		t.Fatalf("expected recovered=false")
	}
	if message != "invalid_recording" {
		t.Fatalf("message=%q", message)
	}
}

func TestIsRecordingInterruptedForFailover(t *testing.T) {
	if !isRecordingInterruptedForFailover("recording_aborted_after_dvr_lease_loss_owned_by_other") {
		t.Fatalf("expected lease loss to be recoverable")
	}
	if !isRecordingInterruptedForFailover("recording_aborted_during_engine_shutdown") {
		t.Fatalf("expected shutdown to be recoverable")
	}
	if isRecordingInterruptedForFailover("recording_stopped_without_data") {
		t.Fatalf("unexpected recoverable flag")
	}
}

func TestRemainingRecordingSeconds_RoundsUp(t *testing.T) {
	now := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	end := now.Add(1500 * time.Millisecond)

	if got := remainingRecordingSeconds(end, now); got != 2 {
		t.Fatalf("remainingRecordingSeconds=%d", got)
	}
}

func TestNormalizedRecordingType_FallsBackToManual(t *testing.T) {
	if got := normalizedRecordingType(recordingentity.RecordingTypeScheduled); got != recordingentity.RecordingTypeScheduled {
		t.Fatalf("got=%q", got)
	}
	if got := normalizedRecordingType(recordingentity.RecordingTypeUnspecified); got != recordingentity.RecordingTypeManual {
		t.Fatalf("got=%q", got)
	}
}
