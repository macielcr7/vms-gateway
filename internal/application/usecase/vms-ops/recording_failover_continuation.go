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
		statusMessage == "recording_aborted_during_engine_shutdown"
}

func (u Usecase) tryAutoContinueInterruptedRecording(ctx context.Context, rctx requestcontext.RequestContext, original recordingentity.Recording, statusMessage string) {
	if !u.RecordingFailoverAutoContinueEnabled || !isRecordingInterruptedForFailover(statusMessage) {
		return
	}
	original.Status = terminalStatusFailed
	original.StatusMessage = strings.TrimSpace(statusMessage)
	_, _, _ = u.continueInterruptedRecording(ctx, rctx, interruptedRecordingContinuationInput{
		Original:      original,
		StatusMessage: statusMessage,
		MinSeconds:    u.RecordingFailoverAutoContinueMinSeconds,
	})
}

func (u Usecase) continueInterruptedRecording(ctx context.Context, rctx requestcontext.RequestContext, input interruptedRecordingContinuationInput) (recordingentity.Recording, bool, string) {
	if u.Recordings == nil || u.Dvrs == nil || u.Cameras == nil || u.Engine == nil {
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
		if err == nil {
			return replacement, false, "already_recovered"
		}
		return recordingentity.Recording{ID: original.ReplacementRecordingID}, false, "already_recovered"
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

	cameraCtx := withTimeout(ctx, u.PerCameraTimeout)
	defer func() { cancelTimeout(cameraCtx) }()

	replacement, err := u.Recordings.CreateRecording(
		cameraCtx,
		rctx,
		original.DvrID,
		original.CameraID,
		original.UserID,
		normalizedRecordingType(original.RecordingType),
		now,
		original.EndTime.UTC(),
		remainingSeconds,
		"",
	)
	if err != nil {
		return recordingentity.Recording{}, false, "create_replacement_failed"
	}

	rootRecordingID := original.RootRecordingID
	if rootRecordingID == 0 {
		rootRecordingID = original.ID
	}
	if rootRecordingID == 0 {
		return recordingentity.Recording{}, false, "recording_chain_root_unknown"
	}
	if replacement.RootRecordingID != rootRecordingID {
		if err := u.Recordings.SetRootRecording(context.Background(), rctx, replacement.ID, rootRecordingID); err != nil {
			failMsg := "set_chain_root_failed"
			_ = u.Recordings.UpdateRecordingStatus(context.Background(), rctx, replacement.ID, terminalStatusFailed, failMsg, "")
			replacement.Status = terminalStatusFailed
			replacement.StatusMessage = failMsg
			return replacement, false, failMsg
		}
		replacement.RootRecordingID = rootRecordingID
	}

	accepted, message, _, err := u.Engine.StartRecord(cameraCtx, rctx, interfaces.StartRecordInput{
		Dvr:             toEngineDvrRuntime(dvr),
		CameraID:        cam.ID,
		Channel:         cam.Channel,
		StreamType:      cam.StreamType,
		DurationSeconds: remainingSeconds,
		FilePath:        replacement.FilePath,
		RecordingID:     replacement.ID,
	})
	if err != nil || !accepted {
		failMsg := message
		if err != nil {
			failMsg = err.Error()
		}
		if failMsg == "" {
			failMsg = "recording_auto_continue_not_accepted"
		}
		_ = u.Recordings.UpdateRecordingStatus(context.Background(), rctx, replacement.ID, terminalStatusFailed, failMsg, "")
		replacement.Status = terminalStatusFailed
		replacement.StatusMessage = failMsg
		return replacement, false, failMsg
	}

	_ = u.Recordings.SetReplacementRecording(context.Background(), rctx, original.ID, replacement.ID)
	_ = u.Recordings.UpdateRecordingStatus(context.Background(), rctx, replacement.ID, "processing", "", "")
	replacement.Status = "processing"
	replacement.StatusMessage = ""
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

func normalizedRecordingType(value recordingentity.RecordingType) recordingentity.RecordingType {
	switch value {
	case recordingentity.RecordingTypeManual, recordingentity.RecordingTypeMotion, recordingentity.RecordingTypeScheduled:
		return value
	default:
		return recordingentity.RecordingTypeManual
	}
}

func recordingAlreadyHandled(recording recordingentity.Recording, status, statusMessage string) bool {
	return recording.Status == status && strings.TrimSpace(recording.StatusMessage) == strings.TrimSpace(statusMessage)
}

func recordingAlreadyContinued(recording recordingentity.Recording) bool {
	return recording.ReplacementRecordingID != 0
}
