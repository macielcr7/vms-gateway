package vmsops

import (
	"context"
	"sync"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
)

type StartRecordingsItem struct {
	CameraID      uint64
	Seconds       uint32
	RecordingType recording.RecordingType
}

func (u Usecase) StartRecordings(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64, userID uint64, items []StartRecordingsItem, now time.Time) (map[uint64]CameraOperationResult, error) {
	if u.Dvrs == nil || u.Cameras == nil || u.Recordings == nil || u.Engine == nil {
		return nil, interfaces.ErrUnavailable
	}
	if err := validateBatchSize(len(items)); err != nil {
		return nil, err
	}
	seen := make(map[uint64]StartRecordingsItem, len(items))
	unique := make([]StartRecordingsItem, 0, len(items))
	for _, item := range items {
		if previous, ok := seen[item.CameraID]; ok {
			if previous.Seconds != item.Seconds || previous.RecordingType != item.RecordingType {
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
		u.emitDvrOfflineAlert(ctx, rctx, dvr.ID, "start_recordings")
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

	type recordingJob struct {
		cam  camera.Camera
		item StartRecordingsItem
	}
	jobs := make([]recordingJob, 0, len(items))
	for _, it := range items {
		cam, ok := camByID[it.CameraID]
		if !ok {
			setResult(it.CameraID, CameraOperationResult{Status: "skipped", Message: "camera_not_in_dvr"})
			continue
		}
		if cam.Status == camera.CameraStatusOffline {
			u.emitCameraOfflineAlert(ctx, rctx, cam.ID, "start_recordings")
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
		if it.Seconds == 0 {
			setResult(it.CameraID, CameraOperationResult{Status: "skipped", Message: "seconds_invalid"})
			continue
		}

		jobs = append(jobs, recordingJob{cam: cam, item: it})
	}
	runBatch(jobs, u.BatchWorkers, func(job recordingJob) {
		cam, it := job.cam, job.item
		release, err := u.batchAdmission().acquireStart(ctx, dvrID)
		if err != nil {
			setResult(cam.ID, CameraOperationResult{Status: "error", Message: err.Error()})
			return
		}
		defer release()

		cameraCtx, cameraCancel := context.WithTimeout(ctx, u.PerCameraTimeout)
		defer cameraCancel()

		start := now.UTC()
		end := start.Add(time.Duration(it.Seconds) * time.Second)

		rec, err := u.Recordings.CreateRecording(cameraCtx, rctx, dvrID, cam.ID, userID, it.RecordingType, start, end, it.Seconds, "")
		if err != nil {
			setResult(cam.ID, CameraOperationResult{Status: "error", Message: err.Error()})
			return
		}

		accepted, msg, _, err := u.Engine.StartRecord(cameraCtx, rctx, interfaces.StartRecordInput{
			Dvr:             dvrRuntime,
			CameraID:        cam.ID,
			Channel:         cam.Channel,
			StreamType:      cam.StreamType,
			DurationSeconds: it.Seconds,
			FilePath:        rec.FilePath,
			RecordingID:     rec.ID,
		})
		if err != nil || !accepted {
			failMsg := msg
			if err != nil {
				failMsg = err.Error()
			}
			if statusErr := u.writeRecordingStatus(cameraCtx, rctx, rec.ID, "failed", failMsg); statusErr != nil {
				failMsg += "; status_update_failed"
			}

			setResult(cam.ID, CameraOperationResult{Status: "error", Message: failMsg, RecordingID: rec.ID})
			return
		}

		message := ""
		if statusErr := u.writeRecordingStatus(cameraCtx, rctx, rec.ID, "processing", ""); statusErr != nil {
			message = "status_update_failed"
		}
		setResult(cam.ID, CameraOperationResult{Status: "started", Message: message, RecordingID: rec.ID})
	})
	return out, nil
}
