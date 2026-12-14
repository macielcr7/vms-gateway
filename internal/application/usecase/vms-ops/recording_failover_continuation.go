package vmsops

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
)

type interruptedRecordingContinuationInput struct {
	Original      recordingentity.Recording
	StatusMessage string
	MinSeconds    uint32
}

func (u Usecase) nowUTC() time.Time {
	if u.Now != nil {
		return u.Now().UTC()
	}
	return time.Now().UTC()
}

func isRecordingInterruptedForFailover(statusMessage string) bool {
	statusMessage = strings.TrimSpace(statusMessage)
	if statusMessage == "" {
		return false
	}
	return strings.HasPrefix(statusMessage, "recording_aborted_after_dvr_lease_loss") ||
		statusMessage == "recording_aborted_during_engine_shutdown" ||
		statusMessage == "capture_interrupted_by_engine_restart" ||
		statusMessage == "recording_continuation_start_unconfirmed"
}

func (u Usecase) tryAutoContinueInterruptedRecording(ctx context.Context, rctx requestcontext.RequestContext, original recordingentity.Recording, statusMessage string) error {
	if !u.RecordingFailoverAutoContinueEnabled || !isRecordingInterruptedForFailover(statusMessage) {
		return nil
	}
	_, _, message := u.continueInterruptedRecording(ctx, rctx, interruptedRecordingContinuationInput{
		Original:      original,
		StatusMessage: statusMessage,
		MinSeconds:    u.RecordingFailoverAutoContinueMinSeconds,
	})
	if message == "continuation_in_progress" || message == "reserve_replacement_failed" {
		return interfaces.ErrUnavailable
	}
	return nil
}

func (u Usecase) continueInterruptedRecording(ctx context.Context, rctx requestcontext.RequestContext, input interruptedRecordingContinuationInput) (recordingentity.Recording, bool, string) {
	continuations, ok := u.Recordings.(recordingrepo.ContinuationRepository)
	if !ok || u.Dvrs == nil || u.Cameras == nil || u.Engine == nil {
		return recordingentity.Recording{}, false, "unavailable"
	}

	original := input.Original
	if original.ID == 0 || original.DvrID == 0 || original.CameraID == 0 {
		return recordingentity.Recording{}, false, "invalid_recording"
	}

	statusMessage := strings.TrimSpace(input.StatusMessage)
	if statusMessage == "" {
		statusMessage = strings.TrimSpace(original.StatusMessage)
	}
	if original.Status == terminalStatusCompleted {
		return recordingentity.Recording{}, false, "already_completed"
	}
	if !isRecordingInterruptedForFailover(statusMessage) {
		return recordingentity.Recording{}, false, "not_recoverable"
	}
	if original.Status == "processing" {
		return recordingentity.Recording{}, false, "already_processing"
	}
	if original.ReplacementRecordingID != 0 {
		replacement, err := u.Recordings.GetRecording(ctx, rctx, original.ReplacementRecordingID)
		if err == nil && (replacement.Status != "pending" || replacement.ContinuationGeneration == 0) {
			return replacement, false, "already_recovered"
		}
		if err != nil {
			return recordingentity.Recording{ID: original.ReplacementRecordingID}, false, "reserve_replacement_failed"
		}
	}
	if original.EndTime.IsZero() {
		return recordingentity.Recording{}, false, "window_unknown"
	}

	now := u.nowUTC()
	remainingSeconds := remainingRecordingSeconds(original.EndTime.UTC(), now)
	if remainingSeconds == 0 {
		return recordingentity.Recording{}, false, "window_expired"
	}
	if input.MinSeconds > 0 && remainingSeconds < input.MinSeconds {
		return recordingentity.Recording{}, false, "remaining_window_too_short"
	}

	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()

	cam, err := u.Cameras.GetCamera(ctx, rctx, original.CameraID)
	if err != nil {
		return recordingentity.Recording{}, false, "camera_lookup_failed"
	}
	if cam.DvrID != original.DvrID {
		return recordingentity.Recording{}, false, "camera_not_in_dvr"
	}
	if cam.Status == camera.CameraStatusOffline {
		u.emitCameraOfflineAlert(ctx, rctx, cam.ID, "recover_recording")
		return recordingentity.Recording{}, false, "camera_offline"
	}
	if cam.Status != camera.CameraStatusActive {
		return recordingentity.Recording{}, false, "camera_inactive"
	}
	if !cam.RecordingEnabled {
		return recordingentity.Recording{}, false, "recording_disabled"
	}

	dvr, err := u.Dvrs.GetDvrRuntime(ctx, rctx, original.DvrID)
	if err != nil {
		return recordingentity.Recording{}, false, "dvr_lookup_failed"
	}
	if dvr.Status == dvrentity.DvrStatusOffline {
		u.emitDvrOfflineAlert(ctx, rctx, dvr.ID, "recover_recording")
		return recordingentity.Recording{}, false, "dvr_offline"
	}
	if dvr.Status != dvrentity.DvrStatusActive {
		return recordingentity.Recording{}, false, "dvr_inactive"
	}

	// The dispatch deadline must fit within the Database's 30 second start lease.
	cameraCtx, cancelStart := context.WithTimeout(ctx, 20*time.Second)
	defer cancelStart()
	cameraCtx = withTimeout(cameraCtx, u.PerCameraTimeout)
	defer func() { cancelTimeout(cameraCtx) }()

	reservation, err := continuations.ReserveRecordingContinuation(cameraCtx, rctx, original.ID, input.MinSeconds)
	if err != nil {
		return recordingentity.Recording{}, false, "reserve_replacement_failed"
	}
	replacement := reservation.Recording
	if !reservation.Claimed {
		return replacement, false, reservation.Message
	}

	accepted, message, _, err := u.Engine.StartRecord(cameraCtx, rctx, interfaces.StartRecordInput{
		Dvr:                    toEngineDvrRuntime(dvr),
		CameraID:               cam.ID,
		Channel:                cam.Channel,
		StreamType:             cam.StreamType,
		DurationSeconds:        reservation.RemainingSeconds,
		FilePath:               replacement.FilePath,
		RecordingID:            replacement.ID,
		ScheduledEnd:           replacement.EndTime,
		ContinuationGeneration: replacement.ContinuationGeneration,
	})
	if err != nil {
		// The Engine may already have the capture. A retry uses the same recording ID.
		return replacement, false, "continuation_in_progress"
	}

	if !accepted {
		switch message {
		case "recording_transition_in_progress", "media_finalization_in_progress", "media_status_unavailable",
			"recording_capacity_reached", "dvr_session_unavailable", "recording_continuation_start_unconfirmed":
			return replacement, false, "continuation_in_progress"
		}
		if message == "" {
			message = "recording_auto_continue_not_accepted"
		}
		return replacement, false, message
	}
	// The Engine commits the start before opening media and owns all later status writes.
	writeCtx, cancelWrite := u.statusWriteContext(cameraCtx)
	defer cancelWrite()
	if current, err := u.Recordings.GetRecording(writeCtx, rctx, replacement.ID); err == nil {
		return current, current.Status != terminalStatusFailed, "recovered"
	}
	replacement.Status = "processing"
	return replacement, true, "recovered"
}

func remainingRecordingSeconds(end, now time.Time) uint32 {
	if end.IsZero() {
		return 0
	}
	if !end.After(now) {
		return 0
	}
	seconds := uint32(math.Ceil(end.Sub(now).Seconds()))
	if seconds == 0 {
		return 0
	}
	return seconds
}
