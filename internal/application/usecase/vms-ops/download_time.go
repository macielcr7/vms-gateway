package vmsops

import (
	"context"
	"sync"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	replaysessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/vms/time_range"
)

type DownloadTimeItem struct {
	CameraID  uint64
	TimeRange timerange.TimeRange
}

func (u Usecase) DownloadTime(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64, userID uint64, items []DownloadTimeItem) (map[uint64]CameraOperationResult, error) {
	if u.Dvrs == nil || u.Cameras == nil || u.ReplaySessions == nil || u.Engine == nil {
		return nil, interfaces.ErrUnavailable
	}
	if err := validateBatchSize(len(items)); err != nil {
		return nil, err
	}
	seen := make(map[uint64]DownloadTimeItem, len(items))
	unique := make([]DownloadTimeItem, 0, len(items))
	for _, item := range items {
		if previous, ok := seen[item.CameraID]; ok {
			if !previous.TimeRange.Start.Equal(item.TimeRange.Start) || !previous.TimeRange.End.Equal(item.TimeRange.End) {
				return nil, interfaces.ErrInvalidArgument
			}
			continue
		}
		seen[item.CameraID] = item
		unique = append(unique, item)
	}
	items = unique

	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()
	releasePreflight, err := u.batchAdmission().acquireStart(ctx, dvrID)
	if err != nil {
		return nil, err
	}
	defer func() {
		if releasePreflight != nil {
			releasePreflight()
		}
	}()

	dvr, err := u.Dvrs.GetDvrRuntime(ctx, rctx, dvrID)
	if err != nil {
		return nil, err
	}
	out := map[uint64]CameraOperationResult{}
	if dvr.Status == dvrentity.DvrStatusOffline {
		u.emitDvrOfflineAlert(ctx, rctx, dvr.ID, "download_time")
		for _, item := range items {
			out[item.CameraID] = CameraOperationResult{Status: "skipped", Message: "dvr_offline"}
		}
		return out, nil
	}
	dvrRuntime := toEngineDvrRuntime(dvr)
	cams, err := u.Cameras.ListCamerasByDvr(ctx, rctx, dvrID)
	if err != nil {
		return nil, err
	}
	releasePreflight()
	releasePreflight = nil
	camByID := map[uint64]camera.Camera{}
	for _, c := range cams {
		camByID[c.ID] = c
	}

	var mu sync.Mutex
	setResult := func(cameraID uint64, result CameraOperationResult) {
		mu.Lock()
		defer mu.Unlock()
		out[cameraID] = result
	}

	maxRange := time.Hour
	if u.ReplayMaxRangeProvider != nil {
		maxRange = u.ReplayMaxRangeProvider.MaxReplayRange(ctx, rctx)
	}
	if maxRange <= 0 {
		maxRange = time.Hour
	}

	type replayJob struct {
		cam  camera.Camera
		item DownloadTimeItem
	}
	jobs := make([]replayJob, 0, len(items))
	for _, it := range items {
		cam, ok := camByID[it.CameraID]
		if !ok {
			setResult(it.CameraID, CameraOperationResult{Status: "skipped", Message: "camera_not_in_dvr"})
			continue
		}
		if cam.Status == camera.CameraStatusOffline {
			u.emitCameraOfflineAlert(ctx, rctx, cam.ID, "download_time")
			setResult(it.CameraID, CameraOperationResult{Status: "skipped", Message: "camera_offline"})
			continue
		}
		if cam.Status != camera.CameraStatusActive {
			setResult(it.CameraID, CameraOperationResult{Status: "skipped", Message: "camera_inactive"})
			continue
		}
		if !cam.RecordingEnabled {
			setResult(it.CameraID, CameraOperationResult{Status: "skipped", Message: "recording_disabled"})
			continue
		}
		if err := it.TimeRange.Validate(); err != nil {
			setResult(it.CameraID, CameraOperationResult{Status: "skipped", Message: "time_range_invalid"})
			continue
		}
		if it.TimeRange.End.Sub(it.TimeRange.Start) > maxRange {
			setResult(it.CameraID, CameraOperationResult{Status: "skipped", Message: "time_range_too_large"})
			continue
		}

		jobs = append(jobs, replayJob{cam: cam, item: it})
	}
	runBatch(jobs, u.BatchWorkers, func(job replayJob) {
		cam, it := job.cam, job.item
		release, err := u.batchAdmission().acquireStart(ctx, dvrID)
		if err != nil {
			setResult(cam.ID, CameraOperationResult{Status: "error", Message: err.Error()})
			return
		}
		defer release()

		cameraCtx, cameraCancel := context.WithTimeout(ctx, u.PerCameraTimeout)
		defer cameraCancel()

		if equivalent, found, err := u.findEquivalentCompletedReplaySession(cameraCtx, rctx, replaysessionentity.ReplaySession{
			DvrID:     dvrID,
			CameraID:  cam.ID,
			StartTime: it.TimeRange.Start.UTC(),
			EndTime:   it.TimeRange.End.UTC(),
		}); err != nil {
			setResult(cam.ID, CameraOperationResult{Status: "error", Message: err.Error()})
			return
		} else if found {
			setResult(cam.ID, CameraOperationResult{
				Status:          "started",
				Message:         "already_available",
				ReplaySessionID: equivalent.ID,
			})
			return
		}

		rs, err := u.ReplaySessions.CreateReplaySession(cameraCtx, rctx, dvrID, cam.ID, userID, it.TimeRange.Start.UTC(), it.TimeRange.End.UTC(), "")
		if err != nil {
			setResult(cam.ID, CameraOperationResult{Status: "error", Message: err.Error()})
			return
		}

		accepted, msg, _, err := u.Engine.DownloadReplay(cameraCtx, rctx, interfaces.DownloadReplayInput{
			Dvr:               dvrRuntime,
			CameraID:          cam.ID,
			Channel:           cam.Channel,
			StreamType:        cam.StreamType,
			Start:             it.TimeRange.Start.UTC(),
			End:               it.TimeRange.End.UTC(),
			FilePath:          rs.FilePath,
			ReplaySessionID:   rs.ID,
			CaptureGeneration: rs.CaptureGeneration,
		})
		if err != nil {
			// A transport error does not prove the Engine failed to start.
			setResult(cam.ID, CameraOperationResult{Status: "error", Message: err.Error(), ReplaySessionID: rs.ID})
			return
		}
		if !accepted {
			failMsg := msg
			if statusErr := u.writeReplayStatus(cameraCtx, rctx, rs.ID, "failed", failMsg); statusErr != nil {
				failMsg += "; status_update_failed"
			}

			setResult(cam.ID, CameraOperationResult{Status: "error", Message: failMsg, ReplaySessionID: rs.ID})
			return
		}

		message := ""
		if statusErr := u.writeReplayStatus(cameraCtx, rctx, rs.ID, "downloading", ""); statusErr != nil {
			message = "status_update_failed"
		}
		setResult(cam.ID, CameraOperationResult{Status: "started", Message: message, ReplaySessionID: rs.ID})
	})
	return out, nil
}
