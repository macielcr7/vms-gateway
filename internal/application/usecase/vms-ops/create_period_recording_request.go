package vmsops

import (
	"context"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	periodrecordingrequestentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/period_recording_request"
)

func (u Usecase) CreatePeriodRecordingRequest(ctx context.Context, rctx requestcontext.RequestContext, dvrID, cameraID, userID uint64, startTime, endTime time.Time) (periodrecordingrequestentity.PeriodRecordingRequest, error) {
	return u.reservePeriod(ctx, rctx, dvrID, cameraID, userID, startTime, endTime, false)
}

func (u Usecase) CreateTimelineRecovery(ctx context.Context, rctx requestcontext.RequestContext, dvrID, cameraID, userID uint64, startTime, endTime time.Time) (periodrecordingrequestentity.PeriodRecordingRequest, error) {
	if endTime.After(time.Now()) || startTime.Nanosecond() != 0 || endTime.Nanosecond() != 0 || endTime.Sub(startTime) > 24*time.Hour {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, interfaces.ErrInvalidArgument
	}
	return u.reservePeriod(ctx, rctx, dvrID, cameraID, userID, startTime, endTime, true)
}

func (u Usecase) reservePeriod(ctx context.Context, rctx requestcontext.RequestContext, dvrID, cameraID, userID uint64, startTime, endTime time.Time, assisted bool) (periodrecordingrequestentity.PeriodRecordingRequest, error) {
	if u.Dvrs == nil || u.Cameras == nil || u.PeriodRecordingRequests == nil {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, interfaces.ErrUnavailable
	}
	if dvrID == 0 || cameraID == 0 || userID == 0 {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, interfaces.ErrInvalidArgument
	}

	startTime = startTime.UTC()
	endTime = endTime.UTC()
	if startTime.IsZero() || endTime.IsZero() || !endTime.After(startTime) {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, interfaces.ErrInvalidArgument
	}

	maxRange := time.Hour
	if u.ReplayMaxRangeProvider != nil {
		maxRange = u.ReplayMaxRangeProvider.MaxReplayRange(ctx, rctx)
	}
	if maxRange <= 0 {
		maxRange = time.Hour
	}
	if endTime.Sub(startTime) > maxRange {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, interfaces.ErrInvalidArgument
	}

	dvr, err := u.Dvrs.GetDvrRuntime(ctx, rctx, dvrID)
	if err != nil {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, err
	}
	if dvr.Status != dvrentity.DvrStatusActive {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, interfaces.ErrConflict
	}

	camera, err := u.Cameras.GetCamera(ctx, rctx, cameraID)
	if err != nil {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, err
	}
	if camera.DvrID != dvrID {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, interfaces.ErrConflict
	}
	if camera.Status != cameraentity.CameraStatusActive || !camera.RecordingEnabled {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, interfaces.ErrConflict
	}

	releaseAt := endTime.Add(59 * time.Second)
	return u.PeriodRecordingRequests.CreatePeriodRecordingRequest(ctx, rctx, dvrID, cameraID, userID, startTime, endTime, releaseAt, assisted)
}
