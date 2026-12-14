package vmsops

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	timerange "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/time_range"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
)

type admissionRecordingRepo struct {
	recordingrepo.Repository
	created atomic.Int32
	update  func(context.Context, uint64, string) error
}

func (r *admissionRecordingRepo) CreateRecording(_ context.Context, _ requestcontext.RequestContext, _, cameraID, _ uint64, _ recording.RecordingType, _, _ time.Time, _ uint32, _ string) (recording.Recording, error) {
	r.created.Add(1)
	return recording.Recording{ID: 100 + cameraID}, nil
}

func (r *admissionRecordingRepo) UpdateRecordingStatus(ctx context.Context, _ requestcontext.RequestContext, id uint64, status, _, _ string, _ *uint64) error {
	if r.update != nil {
		return r.update(ctx, id, status)
	}
	return nil
}

func TestBatchAdmission_SeparatesControlAndDVRLimits(t *testing.T) {
	a := NewBatchAdmission(2, 1, 1)
	first, err := a.acquireStart(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer first()
	second, err := a.acquireStart(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	defer second()

	control, err := a.acquireControl(context.Background())
	if err != nil {
		t.Fatalf("control capacity should be reserved: %v", err)
	}
	control()

	for _, dvrID := range []uint64{1, 3} {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		_, err := a.acquireStart(ctx, dvrID)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("dvr %d: got %v", dvrID, err)
		}
	}
	// Canceled waiters must not retain a DVR entry.
	a.mu.Lock()
	_, retained := a.dvrs[3]
	a.mu.Unlock()
	if retained {
		t.Fatal("canceled waiter retained DVR admission entry")
	}
}

func TestRunBatch_UsesConfiguredWorkerCount(t *testing.T) {
	entered := make(chan int, 4)
	release := make(chan struct{})
	done := make(chan struct{})
	go func() {
		runBatch([]int{1, 2, 3, 4}, 2, func(i int) { entered <- i; <-release })
		close(done)
	}()
	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("worker did not start")
		}
	}
	select {
	case <-entered:
		t.Fatal("more workers than configured")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("workers did not finish")
	}
}

func TestStartRecordings_CancelDropsQueuedMutationsAndKeepsResults(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	engine := &mixedBatchEngine{started: make(chan uint64, 3), release: make(chan struct{})}
	recordings := &admissionRecordingRepo{}
	u := Usecase{Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, Status: dvr.DvrStatusActive}}, Cameras: mixedBatchCameras(), Recordings: recordings,
		Engine: engine, BatchWorkers: 3, BatchAdmission: NewBatchAdmission(4, 1, 1), PerCameraTimeout: time.Second}
	items := []StartRecordingsItem{{CameraID: 1, Seconds: 1}, {CameraID: 2, Seconds: 1}, {CameraID: 6, Seconds: 1}}
	done := make(chan mixedBatchOutcome, 1)
	go func() {
		results, err := u.StartRecordings(ctx, requestcontext.RequestContext{}, 1, 1, items, time.Now())
		done <- mixedBatchOutcome{results, err}
	}()
	select {
	case <-engine.started:
	case <-time.After(time.Second):
		t.Fatal("first mutation did not start")
	}
	cancel()
	select {
	case result := <-done:
		if result.err != nil || len(result.results) != 3 {
			t.Fatalf("results=%v err=%v", result.results, result.err)
		}
		for _, item := range items {
			if result.results[item.CameraID].Status != "error" {
				t.Fatalf("camera %d: %+v", item.CameraID, result.results[item.CameraID])
			}
		}
	case <-time.After(time.Second):
		t.Fatal("batch did not cancel")
	}
	if got := recordings.created.Load(); got != 1 {
		t.Fatalf("created %d recordings, want 1", got)
	}
}

func TestBatchValidationRejectsConflictingDuplicatesBeforeMutation(t *testing.T) {
	recordings := &admissionRecordingRepo{}
	var renewals atomic.Int32
	u := Usecase{Dvrs: fakeDvrsRepo{}, Cameras: mixedBatchCameras(), Recordings: recordings, ReplaySessions: &mixedBatchReplays{}, Engine: panicEnginePort{},
		LiveStreamSessions: liveStreamSessionRepoSpy{renewFn: func(_ context.Context, _ requestcontext.RequestContext, id uint64, _ *string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
			renewals.Add(1)
			return livestreamsessionentity.LiveStreamSession{ID: id}, nil
		}}}
	_, err := u.StartRecordings(context.Background(), requestcontext.RequestContext{}, 1, 1, []StartRecordingsItem{{CameraID: 1, Seconds: 1}, {CameraID: 1, Seconds: 2}}, time.Now())
	if !errors.Is(err, interfaces.ErrInvalidArgument) {
		t.Fatalf("recording conflict: %v", err)
	}
	start := time.Now()
	_, err = u.DownloadTime(context.Background(), requestcontext.RequestContext{}, 1, 1, []DownloadTimeItem{{CameraID: 1}, {CameraID: 1, TimeRange: timerange.TimeRange{Start: start, End: start.Add(time.Minute)}}})
	if !errors.Is(err, interfaces.ErrInvalidArgument) {
		t.Fatalf("replay conflict: %v", err)
	}
	streamA, streamB := "a", "b"
	_, err = u.BatchHeartbeatStreamSessions(context.Background(), requestcontext.RequestContext{}, []BatchHeartbeatStreamSessionItem{{SessionID: 1, StreamID: &streamA}, {SessionID: 1, StreamID: &streamB}})
	if !errors.Is(err, interfaces.ErrInvalidArgument) {
		t.Fatalf("heartbeat conflict: %v", err)
	}
	if recordings.created.Load() != 0 || renewals.Load() != 0 {
		t.Fatal("conflicting batch mutated state")
	}

	_, err = u.BatchHeartbeatStreamSessions(context.Background(), requestcontext.RequestContext{}, []BatchHeartbeatStreamSessionItem{{SessionID: 1, StreamID: &streamA}, {SessionID: 1, StreamID: &streamA}})
	if err != nil || renewals.Load() != 1 {
		t.Fatalf("identical heartbeat duplicate: err=%v calls=%d", err, renewals.Load())
	}
}

func TestStartRecordings_StatusWriteHasDetachedDeadlineAndReportsFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	engine := &mixedBatchEngine{started: make(chan uint64, 1), release: make(chan struct{})}
	var mu sync.Mutex
	var writeErr error
	recordings := &admissionRecordingRepo{update: func(ctx context.Context, _ uint64, _ string) error {
		mu.Lock()
		if ctx.Err() != nil {
			writeErr = errors.New("status context inherited cancellation")
		}
		if _, ok := ctx.Deadline(); !ok {
			writeErr = errors.New("status context has no deadline")
		}
		mu.Unlock()
		<-ctx.Done()
		return ctx.Err()
	}}
	u := Usecase{Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1}}, Cameras: mixedBatchCameras(), Recordings: recordings, Engine: engine,
		BatchAdmission: NewBatchAdmission(1, 1, 1), PerCameraTimeout: time.Second, StatusWriteTimeout: 30 * time.Millisecond}
	done := make(chan mixedBatchOutcome, 1)
	go func() {
		results, err := u.StartRecordings(ctx, requestcontext.RequestContext{}, 1, 1, []StartRecordingsItem{{CameraID: 1, Seconds: 1}}, time.Now())
		done <- mixedBatchOutcome{results, err}
	}()
	select {
	case <-engine.started:
	case <-time.After(time.Second):
		t.Fatal("engine did not start")
	}
	cancel()
	select {
	case result := <-done:
		if result.err != nil || result.results[1].Message != "context canceled; status_update_failed" {
			t.Fatalf("result=%+v err=%v", result.results, result.err)
		}
	case <-time.After(time.Second):
		t.Fatal("status write exceeded bounded deadline")
	}
	mu.Lock()
	defer mu.Unlock()
	if writeErr != nil {
		t.Fatal(writeErr)
	}
}
