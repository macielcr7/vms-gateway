package vmsops

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
)

func TestCleanupExpiredStreamSessions_ContinuesAfterFailureAndRetainsIntent(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	var deleted, deferred, stops []uint64
	u := Usecase{
		Now:     func() time.Time { return now },
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1}, {ID: 20, DvrID: 1}, {ID: 30, DvrID: 1}}},
		LiveStreamSessions: liveStreamSessionRepoSpy{
			listExpiredFn: func(context.Context, requestcontext.RequestContext, uint32) ([]livestreamsessionentity.LiveStreamSession, error) {
				return []livestreamsessionentity.LiveStreamSession{{ID: 1, CameraID: 10, ExpiresAt: now.Add(-time.Minute)}, {ID: 2, CameraID: 20, ExpiresAt: now.Add(-2 * time.Minute)}, {ID: 3, CameraID: 30, ExpiresAt: now.Add(-3 * time.Minute)}}, nil
			},
			deleteExpiredFn: func(_ context.Context, _ requestcontext.RequestContext, id uint64) (livestreamsessionentity.DeleteResult, error) {
				deleted = append(deleted, id)
				return livestreamsessionentity.DeleteResult{Deleted: true}, nil
			},
			deferExpiredFn: func(_ context.Context, _ requestcontext.RequestContext, id uint64) (bool, uint32, error) {
				deferred = append(deferred, id)
				return true, 1, nil
			},
		},
		Engine: liveEngineSpy{stopLiveFn: func(_ context.Context, _ requestcontext.RequestContext, id uint64) (bool, string, error) {
			stops = append(stops, id)
			switch id {
			case 10:
				return false, "", errors.New("engine unavailable")
			case 20:
				return false, "active_sessions", nil
			default:
				return true, "stopped", nil
			}
		}},
	}
	out, err := u.CleanupExpiredStreamSessions(context.Background(), requestcontext.RequestContext{}, 10)
	if err == nil {
		t.Fatal("expected failure from the first camera")
	}
	if !reflect.DeepEqual(stops, []uint64{10, 20, 30}) || !reflect.DeepEqual(deferred, []uint64{1, 2}) || !reflect.DeepEqual(deleted, []uint64{3}) {
		t.Fatalf("stops=%v deferred=%v deleted=%v", stops, deferred, deleted)
	}
	if out.FailedCameras != 1 || out.DeferredCameras != 2 || out.PrunedSessions != 2 || out.DeletedSessions != 1 || out.OldestObservedAge != 3*time.Minute {
		t.Fatalf("progress=%+v", out)
	}
}

func TestStopStreamSession_PausedRetainsExpiredMarker(t *testing.T) {
	stopCalled := false
	u := Usecase{PauseLiveStreamReconciliation: true,
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1}}},
		LiveStreamSessions: liveStreamSessionRepoSpy{expireFn: func(_ context.Context, _ requestcontext.RequestContext, id uint64) (livestreamsessionentity.DeleteResult, error) {
			return livestreamsessionentity.DeleteResult{Deleted: true, Session: livestreamsessionentity.LiveStreamSession{ID: id, CameraID: 10, DvrID: 1}}, nil
		}},
		Engine: liveEngineSpy{stopLiveFn: func(context.Context, requestcontext.RequestContext, uint64) (bool, string, error) {
			stopCalled = true
			return true, "stopped", nil
		}},
	}
	out, err := u.StopStreamSession(context.Background(), requestcontext.RequestContext{}, 55)
	if err != nil || out.ProducerAction != "stop_failed" || out.Message != "reconciliation_paused" || stopCalled {
		t.Fatalf("out=%+v err=%v stop=%v", out, err, stopCalled)
	}
}

func TestCleanupExpiredStreamSessions_TwoReplicasAreIdempotent(t *testing.T) {
	var mu sync.Mutex
	listed := make(chan struct{}, 2)
	proceed := make(chan struct{})
	producerActive, markerPresent := true, true
	stopCount, deleteCount := 0, 0
	repo := liveStreamSessionRepoSpy{
		listExpiredFn: func(context.Context, requestcontext.RequestContext, uint32) ([]livestreamsessionentity.LiveStreamSession, error) {
			listed <- struct{}{}
			<-proceed
			return []livestreamsessionentity.LiveStreamSession{{ID: 55, CameraID: 10, DvrID: 1}}, nil
		},
		deleteExpiredFn: func(_ context.Context, _ requestcontext.RequestContext, id uint64) (livestreamsessionentity.DeleteResult, error) {
			mu.Lock()
			defer mu.Unlock()
			if !markerPresent {
				return livestreamsessionentity.DeleteResult{}, nil
			}
			markerPresent = false
			deleteCount++
			return livestreamsessionentity.DeleteResult{Deleted: true, Session: livestreamsessionentity.LiveStreamSession{ID: id}}, nil
		},
	}
	engine := liveEngineSpy{stopLiveFn: func(context.Context, requestcontext.RequestContext, uint64) (bool, string, error) {
		mu.Lock()
		defer mu.Unlock()
		if !producerActive {
			return true, "already_stopped", nil
		}
		producerActive = false
		stopCount++
		return true, "stopped", nil
	}}
	u := Usecase{Cameras: fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1}}}, LiveStreamSessions: repo, Engine: engine}
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			_, err := u.CleanupExpiredStreamSessions(context.Background(), requestcontext.RequestContext{}, 10)
			results <- err
		}()
	}
	for i := 0; i < 2; i++ {
		select {
		case <-listed:
		case <-time.After(time.Second):
			t.Fatal("replica did not list")
		}
	}
	close(proceed)
	for i := 0; i < 2; i++ {
		select {
		case err := <-results:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("replica did not finish")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if stopCount != 1 || deleteCount != 1 || markerPresent {
		t.Fatalf("stop=%d delete=%d marker=%v", stopCount, deleteCount, markerPresent)
	}
}

func TestCleanupExpiredStreamSessions_RetriesAfterDeleteFailure(t *testing.T) {
	var mu sync.Mutex
	remaining := map[uint64]bool{1: true, 2: true}
	failFirst := true
	repo := liveStreamSessionRepoSpy{
		listExpiredFn: func(context.Context, requestcontext.RequestContext, uint32) ([]livestreamsessionentity.LiveStreamSession, error) {
			mu.Lock()
			defer mu.Unlock()
			items := make([]livestreamsessionentity.LiveStreamSession, 0, len(remaining))
			for _, id := range []uint64{1, 2} {
				if remaining[id] {
					items = append(items, livestreamsessionentity.LiveStreamSession{ID: id, CameraID: id * 10, DvrID: 1})
				}
			}
			return items, nil
		},
		deleteExpiredFn: func(_ context.Context, _ requestcontext.RequestContext, id uint64) (livestreamsessionentity.DeleteResult, error) {
			mu.Lock()
			defer mu.Unlock()
			if id == 1 && failFirst {
				failFirst = false
				return livestreamsessionentity.DeleteResult{}, errors.New("database unavailable")
			}
			delete(remaining, id)
			return livestreamsessionentity.DeleteResult{Deleted: true}, nil
		},
	}
	u := Usecase{Cameras: fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1}, {ID: 20, DvrID: 1}}}, LiveStreamSessions: repo, Engine: liveEngineSpy{}}
	first, err := u.CleanupExpiredStreamSessions(context.Background(), requestcontext.RequestContext{}, 10)
	if err == nil || first.DeletedSessions != 1 || !remaining[1] || remaining[2] {
		t.Fatalf("first=%+v err=%v remaining=%v", first, err, remaining)
	}
	second, err := u.CleanupExpiredStreamSessions(context.Background(), requestcontext.RequestContext{}, 10)
	if err != nil || second.DeletedSessions != 1 || len(remaining) != 0 {
		t.Fatalf("second=%+v err=%v remaining=%v", second, err, remaining)
	}
}

func TestCleanupExpiredStreamSessions_UnavailableWithoutDependencies(t *testing.T) {
	_, err := (Usecase{}).CleanupExpiredStreamSessions(context.Background(), requestcontext.RequestContext{}, 10)
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestCleanupExpiredStreamSessions_IgnoresNotFoundDeletes(t *testing.T) {
	u := Usecase{
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Status: camera.CameraStatusActive}}},
		LiveStreamSessions: liveStreamSessionRepoSpy{
			listExpiredFn: func(_ context.Context, _ requestcontext.RequestContext, limit uint32) ([]livestreamsessionentity.LiveStreamSession, error) {
				if limit != 5 {
					t.Fatalf("limit=%d want 5", limit)
				}
				return []livestreamsessionentity.LiveStreamSession{{ID: 55, DvrID: 1, CameraID: 10}}, nil
			},
			deleteExpiredFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
				return livestreamsessionentity.DeleteResult{}, interfaces.ErrNotFound
			},
		},
		Engine:        liveEngineSpy{},
		GlobalTimeout: time.Second,
	}

	out, err := u.CleanupExpiredStreamSessions(context.Background(), requestcontext.RequestContext{}, 5)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if out.ExpiredSessions != 1 || out.DeletedSessions != 0 || out.StoppedCameras != 1 {
		t.Fatalf("unexpected out=%+v", out)
	}
}
