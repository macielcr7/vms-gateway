package vmsops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
)

func liveStartTestUsecase(cameras []camera.Camera, repo liveStreamSessionRepoSpy, engine liveEngineSpy) Usecase {
	return Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1}}, Cameras: fakeCamerasRepo{cams: cameras},
		LiveStreamSessions: repo, Engine: engine, BatchWorkers: 4,
		BatchAdmission: NewBatchAdmission(4, 1, 2), GlobalTimeout: 2 * time.Second,
		PerCameraTimeout: time.Second, LiveStartTimeout: 80 * time.Millisecond,
	}
}

func liveStartTestCamera(id uint64) camera.Camera {
	return camera.Camera{ID: id, DvrID: 1, Channel: uint32(id), StreamType: camera.StreamTypeMain, Status: camera.CameraStatusActive, StreamingEnabled: true}
}

func TestStartStreams_PreparationHasIndependentStartBudget(t *testing.T) {
	var creates, starts atomic.Int32
	repo := liveStreamSessionRepoSpy{createFn: func(ctx context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
		creates.Add(1)
		select {
		case <-time.After(120 * time.Millisecond):
		case <-ctx.Done():
			return livestreamsessionentity.LiveStreamSession{}, ctx.Err()
		}
		return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: dvrID, CameraID: cameraID, UserID: userID, StreamID: streamID}, nil
	}}
	engine := liveEngineSpy{startLiveFn: func(ctx context.Context, _ requestcontext.RequestContext, in interfaces.StartLiveInput) (bool, string, string, error) {
		starts.Add(1)
		select {
		case <-time.After(20 * time.Millisecond):
			return true, "", defaultLiveStreamID(in.Dvr.ID, in.CameraID), nil
		case <-ctx.Done():
			return false, "", "", ctx.Err()
		}
	}}
	u := liveStartTestUsecase([]camera.Camera{liveStartTestCamera(10)}, repo, engine)
	out, err := u.StartStreams(context.Background(), requestcontext.RequestContext{}, 1, []uint64{10})
	if err != nil || out[10].Status != "started" || creates.Load() != 1 || starts.Load() != 1 {
		t.Fatalf("result=%+v err=%v creates=%d starts=%d", out[10], err, creates.Load(), starts.Load())
	}
}

func TestStartStreams_FallbackSharesDeadlineAndExpiresOneSession(t *testing.T) {
	var creates, starts, expires atomic.Int32
	var firstDeadline, secondDeadline time.Time
	repo := liveStreamSessionRepoSpy{
		createFn: func(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
			creates.Add(1)
			return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: dvrID, CameraID: cameraID, UserID: userID, StreamID: streamID}, nil
		},
		expireFn: func(ctx context.Context, _ requestcontext.RequestContext, id uint64) (livestreamsessionentity.DeleteResult, error) {
			if ctx.Err() != nil || id != 55 {
				t.Errorf("invalid compensation: ctx=%v id=%d", ctx.Err(), id)
			}
			expires.Add(1)
			return livestreamsessionentity.DeleteResult{Deleted: true}, nil
		},
	}
	engine := liveEngineSpy{startLiveFn: func(ctx context.Context, _ requestcontext.RequestContext, _ interfaces.StartLiveInput) (bool, string, string, error) {
		n := starts.Add(1)
		if n == 1 {
			firstDeadline, _ = ctx.Deadline()
			return false, "stream_start_failed", "", nil
		}
		secondDeadline, _ = ctx.Deadline()
		<-ctx.Done()
		return false, "", "", ctx.Err()
	}}
	u := liveStartTestUsecase([]camera.Camera{liveStartTestCamera(10)}, repo, engine)
	out, err := u.StartStreamsWithPreference(context.Background(), requestcontext.RequestContext{}, 1, []uint64{10}, camera.StreamTypeSub)
	if err != nil || out[10].Message != context.DeadlineExceeded.Error() || creates.Load() != 1 || starts.Load() != 2 || expires.Load() != 1 || firstDeadline.IsZero() || !firstDeadline.Equal(secondDeadline) {
		t.Fatalf("result=%+v err=%v creates=%d starts=%d expires=%d deadlines=%v/%v", out[10], err, creates.Load(), starts.Load(), expires.Load(), firstDeadline, secondDeadline)
	}
}

func TestStartStreams_ParentCancellationAfterCreateCompensatesWithoutStarting(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var creates, starts, expires atomic.Int32
	repo := liveStreamSessionRepoSpy{
		createFn: func(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
			creates.Add(1)
			cancel()
			return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: dvrID, CameraID: cameraID, UserID: userID, StreamID: streamID}, nil
		},
		expireFn: func(ctx context.Context, _ requestcontext.RequestContext, id uint64) (livestreamsessionentity.DeleteResult, error) {
			if ctx.Err() != nil || id != 55 {
				t.Errorf("invalid compensation: ctx=%v id=%d", ctx.Err(), id)
			}
			expires.Add(1)
			return livestreamsessionentity.DeleteResult{Deleted: true}, nil
		},
	}
	u := liveStartTestUsecase([]camera.Camera{liveStartTestCamera(10)}, repo, liveEngineSpy{startLiveFn: func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (bool, string, string, error) {
		starts.Add(1)
		return true, "", "", nil
	}})
	out, err := u.StartStreams(ctx, requestcontext.RequestContext{}, 1, []uint64{10})
	if err != nil || out[10].Message != context.Canceled.Error() || creates.Load() != 1 || starts.Load() != 0 || expires.Load() != 1 {
		t.Fatalf("result=%+v err=%v creates=%d starts=%d expires=%d", out[10], err, creates.Load(), starts.Load(), expires.Load())
	}
}

func TestStartStreams_ExpiredCallerAfterAcceptedStartStopsFreshProducer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var expires, stops atomic.Int32
	repo := liveStreamSessionRepoSpy{
		createFn: func(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
			return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: dvrID, CameraID: cameraID, UserID: userID, StreamID: streamID}, nil
		},
		expireFn: func(ctx context.Context, _ requestcontext.RequestContext, id uint64) (livestreamsessionentity.DeleteResult, error) {
			if ctx.Err() != nil || id != 55 {
				t.Errorf("invalid compensation: ctx=%v id=%d", ctx.Err(), id)
			}
			expires.Add(1)
			return livestreamsessionentity.DeleteResult{Deleted: true}, nil
		},
	}
	engine := liveEngineSpy{
		startLiveFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.StartLiveInput) (bool, string, string, error) {
			cancel()
			return true, "", defaultLiveStreamID(in.Dvr.ID, in.CameraID), nil
		},
		stopLiveFn: func(ctx context.Context, _ requestcontext.RequestContext, cameraID uint64) (bool, string, error) {
			if ctx.Err() != nil || cameraID != 10 {
				t.Errorf("invalid conditional stop: ctx=%v camera=%d", ctx.Err(), cameraID)
			}
			stops.Add(1)
			return true, "stopped", nil
		},
	}
	u := liveStartTestUsecase([]camera.Camera{liveStartTestCamera(10)}, repo, engine)
	out, err := u.StartStreams(ctx, requestcontext.RequestContext{}, 1, []uint64{10})
	if err != nil || out[10].Status != "error" || out[10].Message != context.Canceled.Error() || expires.Load() != 1 || stops.Load() != 1 {
		t.Fatalf("result=%+v err=%v expires=%d stops=%d", out[10], err, expires.Load(), stops.Load())
	}
}

func TestStartStreams_BatchDeadlineBoundsActiveAndQueuedCameras(t *testing.T) {
	var creates, starts, expires atomic.Int32
	repo := liveStreamSessionRepoSpy{
		createFn: func(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
			creates.Add(1)
			return livestreamsessionentity.LiveStreamSession{ID: cameraID, DvrID: dvrID, CameraID: cameraID, UserID: userID, StreamID: streamID}, nil
		},
		expireFn: func(ctx context.Context, _ requestcontext.RequestContext, _ uint64) (livestreamsessionentity.DeleteResult, error) {
			if ctx.Err() != nil {
				t.Errorf("canceled compensation context: %v", ctx.Err())
			}
			expires.Add(1)
			return livestreamsessionentity.DeleteResult{Deleted: true}, nil
		},
	}
	engine := liveEngineSpy{startLiveFn: func(ctx context.Context, _ requestcontext.RequestContext, _ interfaces.StartLiveInput) (bool, string, string, error) {
		starts.Add(1)
		<-ctx.Done()
		return false, "", "", ctx.Err()
	}}
	cams := []camera.Camera{liveStartTestCamera(1), liveStartTestCamera(2), liveStartTestCamera(3), liveStartTestCamera(4)}
	u := liveStartTestUsecase(cams, repo, engine)
	u.GlobalTimeout, u.LiveStartTimeout = 80*time.Millisecond, time.Second
	out, err := u.StartStreams(context.Background(), requestcontext.RequestContext{}, 1, []uint64{1, 2, 3, 4})
	if err != nil || len(out) != 4 || creates.Load() != 2 || starts.Load() != 2 || expires.Load() != 2 {
		t.Fatalf("results=%+v err=%v creates=%d starts=%d expires=%d", out, err, creates.Load(), starts.Load(), expires.Load())
	}
	for _, result := range out {
		if result.Status != "error" || result.Message != context.DeadlineExceeded.Error() {
			t.Fatalf("unexpected result after batch deadline: %+v", result)
		}
	}
}

func TestStartStreams_CallerDeadlinePrecedesStartAndBatchBudgets(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	var expires atomic.Int32
	repo := liveStreamSessionRepoSpy{
		createFn: func(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
			return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: dvrID, CameraID: cameraID, UserID: userID, StreamID: streamID}, nil
		},
		expireFn: func(ctx context.Context, _ requestcontext.RequestContext, _ uint64) (livestreamsessionentity.DeleteResult, error) {
			if ctx.Err() != nil {
				t.Errorf("canceled compensation context: %v", ctx.Err())
			}
			expires.Add(1)
			return livestreamsessionentity.DeleteResult{Deleted: true}, nil
		},
	}
	engine := liveEngineSpy{startLiveFn: func(ctx context.Context, _ requestcontext.RequestContext, _ interfaces.StartLiveInput) (bool, string, string, error) {
		<-ctx.Done()
		return false, "", "", ctx.Err()
	}}
	u := liveStartTestUsecase([]camera.Camera{liveStartTestCamera(10)}, repo, engine)
	u.LiveStartTimeout = time.Second
	out, err := u.StartStreams(ctx, requestcontext.RequestContext{}, 1, []uint64{10})
	if err != nil || out[10].Message != context.DeadlineExceeded.Error() || expires.Load() != 1 {
		t.Fatalf("result=%+v err=%v expires=%d", out[10], err, expires.Load())
	}
}

func TestStartStreams_CancellationWhileQueuedRespectsAdmission(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan uint64, 4)
	var creates, starts, expires atomic.Int32
	repo := liveStreamSessionRepoSpy{
		createFn: func(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
			creates.Add(1)
			return livestreamsessionentity.LiveStreamSession{ID: cameraID, DvrID: dvrID, CameraID: cameraID, UserID: userID, StreamID: streamID}, nil
		},
		expireFn: func(ctx context.Context, _ requestcontext.RequestContext, _ uint64) (livestreamsessionentity.DeleteResult, error) {
			if ctx.Err() != nil {
				t.Errorf("canceled compensation context: %v", ctx.Err())
			}
			expires.Add(1)
			return livestreamsessionentity.DeleteResult{Deleted: true}, nil
		},
	}
	engine := liveEngineSpy{startLiveFn: func(ctx context.Context, _ requestcontext.RequestContext, in interfaces.StartLiveInput) (bool, string, string, error) {
		starts.Add(1)
		entered <- in.CameraID
		<-ctx.Done()
		return false, "", "", ctx.Err()
	}}
	cams := []camera.Camera{liveStartTestCamera(1), liveStartTestCamera(2), liveStartTestCamera(3), liveStartTestCamera(4)}
	u := liveStartTestUsecase(cams, repo, engine)
	u.LiveStartTimeout = time.Second
	done := make(chan map[uint64]CameraOperationResult, 1)
	go func() {
		out, _ := u.StartStreams(ctx, requestcontext.RequestContext{}, 1, []uint64{1, 2, 3, 4})
		done <- out
	}()
	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("starts did not acquire two slots")
		}
	}
	select {
	case id := <-entered:
		t.Fatalf("camera %d exceeded per-DVR capacity", id)
	default:
	}
	cancel()
	select {
	case out := <-done:
		if len(out) != 4 || creates.Load() != 2 || starts.Load() != 2 || expires.Load() != 2 {
			t.Fatalf("results=%+v creates=%d starts=%d expires=%d", out, creates.Load(), starts.Load(), expires.Load())
		}
		for _, result := range out {
			if result.Status != "error" {
				t.Fatalf("unexpected result after cancellation: %+v", result)
			}
		}
	case <-time.After(time.Second):
		t.Fatal("batch did not stop on caller cancellation")
	}
}

func TestLiveStartInterruptionLogDoesNotIncludeErrorDetails(t *testing.T) {
	var output bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))
	defer slog.SetDefault(old)
	err := fmt.Errorf("sensitive-address-and-token: %w", context.DeadlineExceeded)
	logLiveStartInterruption(context.Background(), context.Background(), context.Background(), 1, 10, "start_live", time.Now(), err)
	if got := output.String(); !strings.Contains(got, `"cause":"upstream_deadline"`) || !strings.Contains(got, `"stage":"start_live"`) || strings.Contains(got, "sensitive-address-and-token") {
		t.Fatalf("unexpected log: %s", got)
	}
}

func TestLiveStartInterruptionCauseRespectsCallerDeadline(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatal("caller deadline not expired")
	}
	var output bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))
	defer slog.SetDefault(old)
	logLiveStartInterruption(ctx, ctx, ctx, 1, 10, "start_live", time.Now(), ctx.Err())
	if !strings.Contains(output.String(), `"cause":"caller_deadline"`) {
		t.Fatalf("unexpected log: %s", output.String())
	}
}
