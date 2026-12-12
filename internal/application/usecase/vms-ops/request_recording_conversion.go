package vmsops

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
)

func (u Usecase) RequestRecordingConversion(ctx context.Context, rctx requestcontext.RequestContext, recordingID uint64) (recordingentity.Recording, error) {
	if u.Recordings == nil || u.RecordingConversions == nil {
		return recordingentity.Recording{}, interfaces.ErrUnavailable
	}
	if recordingID == 0 {
		return recordingentity.Recording{}, interfaces.ErrInvalidArgument
	}

	current, err := u.Recordings.GetRecording(ctx, rctx, recordingID)
	if err != nil {
		return recordingentity.Recording{}, err
	}

	if shouldShortCircuitRecordingConversion(current) {
		return current, nil
	}
	if !canQueueRecordingConversion(current) {
		return recordingentity.Recording{}, interfaces.ErrConflict
	}

	expected := current.ConversionStatus
	updated, err := u.RecordingConversions.UpdateRecordingConversion(ctx, rctx, recordingID, ConversionUpdatePatch{
		ConversionStatus:             "queued",
		ExpectedConversionStatus:     &expected,
		ExpectedConversionGeneration: &current.ConversionGeneration,
	})
	if err != nil {
		return recordingentity.Recording{}, err
	}
	if !updated {
		return recordingentity.Recording{}, interfaces.ErrNotFound
	}

	if u.ManualConversionPublisher != nil {
		_ = u.ManualConversionPublisher.PublishRecording(ctx, current.ID, current.FilePath, current.SourceFrameRate)
	}

	queued, err := u.Recordings.GetRecording(ctx, rctx, recordingID)
	if err != nil {
		current.ConversionStatus = "queued"
		return current, nil
	}
	return queued, nil
}

func shouldShortCircuitRecordingConversion(item recordingentity.Recording) bool {
	switch item.ConversionStatus {
	case "queued", "converting":
		return true
	default:
		return isRecordingAlreadyPlayable(item)
	}
}

func canQueueRecordingConversion(item recordingentity.Recording) bool {
	if item.Status != "completed" {
		return false
	}
	if strings.TrimSpace(item.FilePath) == "" {
		return false
	}
	switch item.ConversionStatus {
	case "pending", "failed", "skipped":
		return !isRecordingAlreadyPlayable(item)
	default:
		return false
	}
}

func isRecordingAlreadyPlayable(item recordingentity.Recording) bool {
	if strings.TrimSpace(item.Mp4FilePath) != "" {
		return true
	}
	return strings.EqualFold(filepath.Ext(strings.TrimSpace(item.FilePath)), ".mp4")
}
