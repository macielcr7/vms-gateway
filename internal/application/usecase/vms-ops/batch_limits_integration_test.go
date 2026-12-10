package vmsops

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
)

func TestStartRecordings_SharedCapacityAndControlReservation(t *testing.T) {
	engine := &mixedBatchEngine{started: make(chan uint64, 8), release: make(chan struct{})}
	recordings := &admissionRecordingRepo{}
	u := Usecase{Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1}}, Cameras: mixedBatchCameras(), Recordings: recordings,
		Engine: engine, BatchWorkers: 3, BatchAdmission: NewBatchAdmission(2, 1, 1), GlobalTimeout: 2 * time.Second, PerCameraTimeout: 2 * time.Second,
		LiveStreamSessions: liveStreamSessionRepoSpy{renewFn: func(_ context.Context, _ requestcontext.RequestContext, id uint64, _ *string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
			return livestreamsessionentity.LiveStreamSession{ID: id}, nil
		}}}
	done := make(chan mixedBatchOutcome, 2)
	go func() {
		result, err := u.StartRecordings(context.Background(), requestcontext.RequestContext{}, 1, 1, []StartRecordingsItem{{CameraID: 1, Seconds: 1}, {CameraID: 2, Seconds: 1}}, time.Now())
		done <- mixedBatchOutcome{result, err}
	}()
	select {
	case <-engine.started:
	case <-time.After(time.Second):
		t.Fatal("first DVR did not start")
	}
	go func() {
		result, err := u.StartRecordings(context.Background(), requestcontext.RequestContext{}, 2, 1, []StartRecordingsItem{{CameraID: 7, Seconds: 1}}, time.Now())
		done <- mixedBatchOutcome{result, err}
	}()
	select {
	case got := <-engine.started:
		if got != 7 {
			t.Fatalf("same DVR exceeded limit: camera %d", got)
		}
	case <-time.After(time.Second):
		t.Fatal("second DVR was blocked by first DVR")
	}
	select {
	case got := <-engine.started:
		t.Fatalf("shared start limit exceeded: camera %d", got)
	case <-time.After(20 * time.Millisecond):
	}
	if _, err := u.HeartbeatStreamSession(context.Background(), requestcontext.RequestContext{}, 99, nil); err != nil {
		t.Fatalf("reserved heartbeat: %v", err)
	}
	close(engine.release)
	for i := 0; i < 2; i++ {
		select {
		case result := <-done:
			if result.err != nil {
				t.Fatal(result.err)
			}
		case <-time.After(time.Second):
			t.Fatal("batch did not finish")
		}
	}
}

func TestBatchItemLimitEnforcedBeforeWork(t *testing.T) {
	u := Usecase{Dvrs: fakeDvrsRepo{}, Cameras: mixedBatchCameras(), Recordings: &admissionRecordingRepo{}, ReplaySessions: &mixedBatchReplays{}, Engine: panicEnginePort{}, LiveStreamSessions: liveStreamSessionRepoSpy{}}
	ids := make([]uint64, MaxBatchItems+1)
	recordings := make([]StartRecordingsItem, MaxBatchItems+1)
	replays := make([]DownloadTimeItem, MaxBatchItems+1)
	heartbeats := make([]BatchHeartbeatStreamSessionItem, MaxBatchItems+1)
	checks := []func() error{
		func() error {
			_, err := u.StartStreams(context.Background(), requestcontext.RequestContext{}, 1, ids)
			return err
		},
		func() error {
			_, err := u.StartRecordings(context.Background(), requestcontext.RequestContext{}, 1, 1, recordings, time.Now())
			return err
		},
		func() error {
			_, err := u.DownloadTime(context.Background(), requestcontext.RequestContext{}, 1, 1, replays)
			return err
		},
		func() error {
			_, err := u.BatchHeartbeatStreamSessions(context.Background(), requestcontext.RequestContext{}, heartbeats)
			return err
		},
		func() error {
			_, err := u.BatchStopStreamSessions(context.Background(), requestcontext.RequestContext{}, ids)
			return err
		},
	}
	for i, check := range checks {
		if err := check(); !errors.Is(err, interfaces.ErrInvalidArgument) {
			t.Fatalf("batch %d: err=%v", i, err)
		}
	}
}
