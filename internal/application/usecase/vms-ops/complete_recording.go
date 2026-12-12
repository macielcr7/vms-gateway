package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
)

type CompleteRecordingInput struct {
	RecordingID     uint64
	Status          string
	Message         string
	SourceFrameRate string
}

func (u Usecase) CompleteRecording(ctx context.Context, rctx requestcontext.RequestContext, input CompleteRecordingInput) error {
	if u.Recordings == nil {
		return interfaces.ErrUnavailable
	}
	if input.RecordingID == 0 {
		return interfaces.ErrInvalidArgument
	}

	status := normalizeTerminalStatus(input.Status)
	if !isTerminalStatus(status) {
		return interfaces.ErrInvalidArgument
	}

	existing := recordingentity.Recording{}
	existingLoaded := false
	statusMessage := ""
	sourceFrameRate := input.SourceFrameRate
	if status == terminalStatusFailed {
		sourceFrameRate = ""
		statusMessage = input.Message
		if current, err := u.Recordings.GetRecording(ctx, rctx, input.RecordingID); err == nil {
			existing = current
			existingLoaded = true
		}
	}
	if err := u.Recordings.UpdateRecordingStatus(ctx, rctx, input.RecordingID, status, statusMessage, sourceFrameRate); err != nil {
		return err
	}
	if status == terminalStatusFailed {
		var recordingForAlert *recordingentity.Recording
		if existingLoaded {
			recordingForAlert = &existing
		}
		u.emitRecordingInterruptedAlert(ctx, rctx, input.RecordingID, statusMessage, recordingForAlert)
		if existingLoaded && !recordingAlreadyHandled(existing, terminalStatusFailed, statusMessage) && !recordingAlreadyContinued(existing) {
			u.tryAutoContinueInterruptedRecording(ctx, rctx, existing, statusMessage)
		}
	}
	return nil
}
