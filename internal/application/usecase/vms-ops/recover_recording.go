package vmsops

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
)

type RecoverRecordingResult struct {
	SourceRecording recordingentity.Recording
	Recording       recordingentity.Recording
	Recovered       bool
	Message         string
}

func (u Usecase) RecoverRecording(ctx context.Context, rctx requestcontext.RequestContext, recordingID uint64) (RecoverRecordingResult, error) {
	if u.Recordings == nil || u.Dvrs == nil || u.Cameras == nil || u.Engine == nil {
		return RecoverRecordingResult{}, interfaces.ErrUnavailable
	}
	if recordingID == 0 {
		return RecoverRecordingResult{}, interfaces.ErrInvalidArgument
	}

	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()

	source, err := u.Recordings.GetRecording(ctx, rctx, recordingID)
	if err != nil {
		return RecoverRecordingResult{}, err
	}

	replacement, recovered, message := u.continueInterruptedRecording(ctx, rctx, interruptedRecordingContinuationInput{
		Original:      source,
		StatusMessage: source.StatusMessage,
	})
	return RecoverRecordingResult{
		SourceRecording: source,
		Recording:       replacement,
		Recovered:       recovered,
		Message:         message,
	}, nil
}
