package vmsops

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	replaysession "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
	timerange "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/time_range"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
	replaysessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
)

type mixedBatchUpdate struct {
	id      uint64
	status  string
	message string
}

type mixedBatchRecordings struct {
	recordingrepo.Repository
	updates chan mixedBatchUpdate
}

func (r *mixedBatchRecordings) CreateRecording(_ context.Context, _ requestcontext.RequestContext, _, cameraID, _ uint64, _ recording.RecordingType, _, _ time.Time, _ uint32, _ string) (recording.Recording, error) {
	return recording.Recording{ID: 100 + cameraID, FilePath: "recording"}, nil
}

func (r *mixedBatchRecordings) UpdateRecordingStatus(_ context.Context, _ requestcontext.RequestContext, id uint64, status, message, _ string, _ *uint64) error {
	r.updates <- mixedBatchUpdate{id: id, status: status, message: message}
	return nil
}

type mixedBatchReplays struct {
	replaysessionrepo.Repository
	updates chan mixedBatchUpdate
}

func (r *mixedBatchReplays) ListReplaySessions(context.Context, requestcontext.RequestContext, pagination.Pagination, replaysessionrepo.ListFilter) ([]replaysession.ReplaySession, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}

func (r *mixedBatchReplays) CreateReplaySession(_ context.Context, _ requestcontext.RequestContext, _, cameraID, _ uint64, _, _ time.Time, _ string) (replaysession.ReplaySession, error) {
	return replaysession.ReplaySession{ID: 100 + cameraID, FilePath: "replay"}, nil
}

func (r *mixedBatchReplays) UpdateReplaySessionStatus(_ context.Context, _ requestcontext.RequestContext, id uint64, status, message, _ string) error {
	r.updates <- mixedBatchUpdate{id: id, status: status, message: message}
	return nil
}

type mixedBatchEngine struct {
	panicEnginePort
	started chan uint64
	release chan struct{}
}

func (e *mixedBatchEngine) run(ctx context.Context, cameraID uint64) (bool, string, uint64, error) {
	select {
	case e.started <- cameraID:
	case <-ctx.Done():
		return false, "", 0, ctx.Err()
	}
	select {
	case <-e.release:
	case <-ctx.Done():
		return false, "", 0, ctx.Err()
	}
	if cameraID == 2 {
		return false, "engine_rejected", 0, nil
	}
	return true, "", 0, nil
}

func (e *mixedBatchEngine) StartRecord(ctx context.Context, _ requestcontext.RequestContext, input interfaces.StartRecordInput) (bool, string, uint64, error) {
	return e.run(ctx, input.CameraID)
}

func (e *mixedBatchEngine) DownloadReplay(ctx context.Context, _ requestcontext.RequestContext, input interfaces.DownloadReplayInput) (bool, string, uint64, error) {
	return e.run(ctx, input.CameraID)
}

type mixedBatchOutcome struct {
	results map[uint64]CameraOperationResult
	err     error
}

func runMixedBatch(t *testing.T, engine *mixedBatchEngine, execute func() (map[uint64]CameraOperationResult, error)) map[uint64]CameraOperationResult {
	t.Helper()
	done := make(chan mixedBatchOutcome, 1)
	go func() {
		results, err := execute()
		done <- mixedBatchOutcome{results: results, err: err}
	}()

	released := false
	defer func() {
		if !released {
			close(engine.release)
		}
	}()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	started := map[uint64]int{}
	for i := 0; i < 2; i++ {
		select {
		case cameraID := <-engine.started:
			started[cameraID]++
		case outcome := <-done:
			t.Fatalf("batch returned before all workers started: %+v", outcome)
		case <-timer.C:
			t.Fatal("timed out waiting for workers")
		}
	}
	close(engine.release)
	released = true
	if want := map[uint64]int{1: 1, 2: 1}; !reflect.DeepEqual(started, want) {
		t.Fatalf("worker calls = %v, want %v", started, want)
	}
	select {
	case outcome := <-done:
		if outcome.err != nil {
			t.Fatalf("batch error: %v", outcome.err)
		}
		return outcome.results
	case <-timer.C:
		t.Fatal("timed out waiting for batch results")
		return nil
	}
}

func mixedBatchCameras() fakeCamerasRepo {
	return fakeCamerasRepo{cams: []camera.Camera{
		{ID: 1, Status: camera.CameraStatusActive, RecordingEnabled: true},
		{ID: 2, Status: camera.CameraStatusActive, RecordingEnabled: true},
		{ID: 3, Status: camera.CameraStatusOffline, RecordingEnabled: true},
		{ID: 4, Status: camera.CameraStatusInactive, RecordingEnabled: true},
		{ID: 5, Status: camera.CameraStatusActive},
		{ID: 6, Status: camera.CameraStatusActive, RecordingEnabled: true},
		{ID: 7, Status: camera.CameraStatusActive, RecordingEnabled: true},
	}}
}

func assertMixedBatchUpdates(t *testing.T, updates <-chan mixedBatchUpdate, successStatus string) {
	t.Helper()
	got := map[mixedBatchUpdate]int{}
	for i := 0; i < 2; i++ {
		select {
		case update := <-updates:
			got[update]++
		default:
			t.Fatalf("received only %d status updates: %v", i, got)
		}
	}
	want := map[mixedBatchUpdate]int{
		{id: 101, status: successStatus}:                        1,
		{id: 102, status: "failed", message: "engine_rejected"}: 1,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("status updates = %v, want %v", got, want)
	}
}

func TestStartRecordings_MixedBatchResults(t *testing.T) {
	engine := &mixedBatchEngine{started: make(chan uint64, 3), release: make(chan struct{})}
	recordings := &mixedBatchRecordings{updates: make(chan mixedBatchUpdate, 3)}
	u := Usecase{
		Dvrs:             fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, Status: dvr.DvrStatusActive}},
		Cameras:          mixedBatchCameras(),
		Recordings:       recordings,
		Engine:           engine,
		GlobalTimeout:    15 * time.Second,
		PerCameraTimeout: 15 * time.Second,
	}
	items := []StartRecordingsItem{
		{CameraID: 1, Seconds: 1}, {CameraID: 2, Seconds: 1}, {CameraID: 1, Seconds: 1},
		{CameraID: 3, Seconds: 1}, {CameraID: 4, Seconds: 1}, {CameraID: 5, Seconds: 1},
		{CameraID: 6}, {CameraID: 8, Seconds: 1},
	}
	got := runMixedBatch(t, engine, func() (map[uint64]CameraOperationResult, error) {
		return u.StartRecordings(context.Background(), requestcontext.RequestContext{}, 1, 1, items, time.Now())
	})
	want := map[uint64]CameraOperationResult{
		1: {Status: "started", RecordingID: 101},
		2: {Status: "error", Message: "engine_rejected", RecordingID: 102},
		3: {Status: "skipped", Message: "camera_offline"},
		4: {Status: "skipped", Message: "camera_inactive"},
		5: {Status: "skipped", Message: "recording_disabled"},
		6: {Status: "skipped", Message: "seconds_invalid"},
		8: {Status: "skipped", Message: "camera_not_in_dvr"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("results = %#v, want %#v", got, want)
	}
	assertMixedBatchUpdates(t, recordings.updates, "processing")
}

func TestDownloadTime_MixedBatchResults(t *testing.T) {
	engine := &mixedBatchEngine{started: make(chan uint64, 3), release: make(chan struct{})}
	replays := &mixedBatchReplays{updates: make(chan mixedBatchUpdate, 3)}
	u := Usecase{
		Dvrs:             fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, Status: dvr.DvrStatusActive}},
		Cameras:          mixedBatchCameras(),
		ReplaySessions:   replays,
		Engine:           engine,
		GlobalTimeout:    15 * time.Second,
		PerCameraTimeout: 15 * time.Second,
	}
	start := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	valid := timerange.TimeRange{Start: start, End: start.Add(time.Minute)}
	tooLarge := timerange.TimeRange{Start: start, End: start.Add(2 * time.Hour)}
	items := []DownloadTimeItem{
		{CameraID: 1, TimeRange: valid}, {CameraID: 2, TimeRange: valid}, {CameraID: 1, TimeRange: valid},
		{CameraID: 3, TimeRange: valid}, {CameraID: 4, TimeRange: valid}, {CameraID: 5, TimeRange: valid},
		{CameraID: 6}, {CameraID: 7, TimeRange: tooLarge}, {CameraID: 8, TimeRange: valid},
	}
	got := runMixedBatch(t, engine, func() (map[uint64]CameraOperationResult, error) {
		return u.DownloadTime(context.Background(), requestcontext.RequestContext{}, 1, 1, items)
	})
	want := map[uint64]CameraOperationResult{
		1: {Status: "started", ReplaySessionID: 101},
		2: {Status: "error", Message: "engine_rejected", ReplaySessionID: 102},
		3: {Status: "skipped", Message: "camera_offline"},
		4: {Status: "skipped", Message: "camera_inactive"},
		5: {Status: "skipped", Message: "recording_disabled"},
		6: {Status: "skipped", Message: "time_range_invalid"},
		7: {Status: "skipped", Message: "time_range_too_large"},
		8: {Status: "skipped", Message: "camera_not_in_dvr"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("results = %#v, want %#v", got, want)
	}
	assertMixedBatchUpdates(t, replays.updates, "downloading")
}
