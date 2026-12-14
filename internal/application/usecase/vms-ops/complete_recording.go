package vmsops

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
)

type CompleteRecordingInput struct {
	CapturedDurationMS     *uint64
	RecordingID            uint64
	Status                 string
	Message                string
	SourceFrameRate        string
	ContinuationGeneration uint64
	StartToken             string
}

func (in CompleteRecordingInput) validDuration() bool {
	ms := in.CapturedDurationMS
	return ms == nil || (*ms > 0 && *ms <= math.MaxInt64/uint64(time.Millisecond))
}

func (u Usecase) CompleteRecording(ctx context.Context, rctx requestcontext.RequestContext, input CompleteRecordingInput) error {
	if u.Recordings == nil {
		return interfaces.ErrUnavailable
	}
	if input.RecordingID == 0 {
		return interfaces.ErrInvalidArgument
	}

	status := normalizeTerminalStatus(input.Status)
	if !isTerminalStatus(status) || !input.validDuration() {
		return interfaces.ErrInvalidArgument
	}

	existing := recordingentity.Recording{}
	existingLoaded := false
	statusMessage := ""
	sourceFrameRate := input.SourceFrameRate
	if status == terminalStatusFailed {
		input.CapturedDurationMS = nil
		sourceFrameRate = ""
		statusMessage = input.Message
		if current, err := u.Recordings.GetRecording(ctx, rctx, input.RecordingID); err == nil {
			existing = current
			existingLoaded = true
		}
	}
	if err := u.Recordings.UpdateRecordingStatus(ctx, rctx, input.RecordingID, status, statusMessage, sourceFrameRate, input.CapturedDurationMS); err != nil {
		return err
	}
	if status == terminalStatusFailed {
		var recordingForAlert *recordingentity.Recording
		if existingLoaded {
			recordingForAlert = &existing
		}
		u.emitRecordingInterruptedAlert(ctx, rctx, input.RecordingID, statusMessage, recordingForAlert)
		if existingLoaded && existing.Status != terminalStatusCompleted {
			existing.Status = terminalStatusFailed
			return u.tryAutoContinueInterruptedRecording(ctx, rctx, existing, statusMessage)
		}
	}
	return nil
}

func (u Usecase) CompleteRecordingContinuation(ctx context.Context, rctx requestcontext.RequestContext, input CompleteRecordingInput) (bool, error) {
	continuations, ok := u.Recordings.(recordingrepo.ContinuationRepository)
	if !ok {
		return false, interfaces.ErrUnavailable
	}
	status := normalizeTerminalStatus(input.Status)
	if input.RecordingID == 0 || input.ContinuationGeneration == 0 || input.StartToken == "" || !isTerminalStatus(status) || !input.validDuration() {
		return false, interfaces.ErrInvalidArgument
	}
	if status == terminalStatusFailed {
		input.CapturedDurationMS = nil
	}
	accepted, changed, err := continuations.UpdateRecordingContinuation(ctx, rctx, input.RecordingID, input.ContinuationGeneration,
		input.StartToken, status, input.Message, input.SourceFrameRate, input.CapturedDurationMS)
	if errors.Is(err, interfaces.ErrNotFound) {
		return false, nil
	}
	if err != nil || !accepted || status != terminalStatusFailed {
		return accepted, err
	}
	current, err := u.Recordings.GetRecording(ctx, rctx, input.RecordingID)
	if err != nil {
		return false, err
	}
	if changed {
		u.emitRecordingInterruptedAlert(ctx, rctx, input.RecordingID, current.StatusMessage, &current)
	}
	return true, u.tryAutoContinueInterruptedRecording(ctx, rctx, current, current.StatusMessage)
}
