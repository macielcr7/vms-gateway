package vmsops

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	livestreamsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_stream_session"
)

type liveStreamSessionRepoSpy struct {
	createFn        func(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, string, uint32) (livestreamsessionentity.LiveStreamSession, error)
	listFn          func(context.Context, requestcontext.RequestContext, pagination.Pagination, livestreamsessionrepo.ListFilter) ([]livestreamsessionentity.LiveStreamSession, pagination.Meta, error)
	getFn           func(context.Context, requestcontext.RequestContext, uint64) (livestreamsessionentity.LiveStreamSession, error)
	renewFn         func(context.Context, requestcontext.RequestContext, uint64, *string, uint32) (livestreamsessionentity.LiveStreamSession, error)
	updateStateFn   func(context.Context, requestcontext.RequestContext, uint64, livestreamsessionrepo.StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error)
	deleteFn        func(context.Context, requestcontext.RequestContext, uint64) (livestreamsessionentity.DeleteResult, error)
	expireFn        func(context.Context, requestcontext.RequestContext, uint64) (livestreamsessionentity.DeleteResult, error)
	deleteExpiredFn func(context.Context, requestcontext.RequestContext, uint64) (livestreamsessionentity.DeleteResult, error)
	deferExpiredFn  func(context.Context, requestcontext.RequestContext, uint64) (bool, uint32, error)
	countFn         func(context.Context, requestcontext.RequestContext, uint64) (uint32, error)
	listExpiredFn   func(context.Context, requestcontext.RequestContext, uint32) ([]livestreamsessionentity.LiveStreamSession, error)
}

func (s liveStreamSessionRepoSpy) CreateLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error) {
	if s.createFn != nil {
		return s.createFn(ctx, rctx, dvrID, cameraID, userID, streamID, ttlSeconds)
	}
	return livestreamsessionentity.LiveStreamSession{}, nil
}

func (s liveStreamSessionRepoSpy) ListLiveStreamSessions(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, filter livestreamsessionrepo.ListFilter) ([]livestreamsessionentity.LiveStreamSession, pagination.Meta, error) {
	if s.listFn != nil {
		return s.listFn(ctx, rctx, p, filter)
	}
	return nil, pagination.Meta{}, nil
}

func (s liveStreamSessionRepoSpy) GetLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.LiveStreamSession, error) {
	if s.getFn != nil {
		return s.getFn(ctx, rctx, sessionID)
	}
	return livestreamsessionentity.LiveStreamSession{}, nil
}

func (s liveStreamSessionRepoSpy) RenewLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64, streamID *string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error) {
	if s.renewFn != nil {
		return s.renewFn(ctx, rctx, sessionID, streamID, ttlSeconds)
	}
	return livestreamsessionentity.LiveStreamSession{}, nil
}

func (s liveStreamSessionRepoSpy) UpdateLiveStreamSessionStreamState(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64, patch livestreamsessionrepo.StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error) {
	if s.updateStateFn != nil {
		return s.updateStateFn(ctx, rctx, sessionID, patch)
	}
	return livestreamsessionentity.LiveStreamSession{
		ID:                  sessionID,
		RequestedStreamType: patch.RequestedStreamType,
		EffectiveStreamType: patch.EffectiveStreamType,
		StreamSwitchReason:  patch.Reason,
		StreamSwitchedAt:    patch.SwitchedAt,
	}, nil
}

func (s liveStreamSessionRepoSpy) DeleteLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
	if s.deleteFn != nil {
		return s.deleteFn(ctx, rctx, sessionID)
	}
	return livestreamsessionentity.DeleteResult{}, nil
}

func (s liveStreamSessionRepoSpy) ExpireLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, id uint64) (livestreamsessionentity.DeleteResult, error) {
	if s.expireFn != nil {
		return s.expireFn(ctx, rctx, id)
	}
	return s.DeleteLiveStreamSession(ctx, rctx, id)
}

func (s liveStreamSessionRepoSpy) DeleteExpiredLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, id uint64) (livestreamsessionentity.DeleteResult, error) {
	if s.deleteExpiredFn != nil {
		return s.deleteExpiredFn(ctx, rctx, id)
	}
	return livestreamsessionentity.DeleteResult{}, nil
}

func (s liveStreamSessionRepoSpy) DeferExpiredLiveStreamSession(ctx context.Context, rctx requestcontext.RequestContext, id uint64) (bool, uint32, error) {
	if s.deferExpiredFn != nil {
		return s.deferExpiredFn(ctx, rctx, id)
	}
	return true, 0, nil
}

func (s liveStreamSessionRepoSpy) CountActiveLiveStreamSessionsByCamera(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64) (uint32, error) {
	if s.countFn != nil {
		return s.countFn(ctx, rctx, cameraID)
	}
	return 0, nil
}

func (s liveStreamSessionRepoSpy) ListExpiredLiveStreamSessions(ctx context.Context, rctx requestcontext.RequestContext, limit uint32) ([]livestreamsessionentity.LiveStreamSession, error) {
	if s.listExpiredFn != nil {
		return s.listExpiredFn(ctx, rctx, limit)
	}
	return nil, nil
}

type liveEngineSpy struct {
	discoverDvrCatalogFn func(context.Context, requestcontext.RequestContext, interfaces.DiscoverDvrCatalogInput) (bool, interfaces.DvrCatalogSnapshot, string, error)
	ensureDvrSessionFn   func(context.Context, requestcontext.RequestContext, interfaces.EnsureDvrSessionInput) (bool, interfaces.DvrSessionCheck, error)
	startLiveFn          func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (bool, string, string, error)
	stopLiveFn           func(context.Context, requestcontext.RequestContext, uint64) (bool, string, error)
	downloadReplayFn     func(context.Context, requestcontext.RequestContext, interfaces.DownloadReplayInput) (bool, string, uint64, error)
}

func (s liveEngineSpy) DiscoverDvrCatalog(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.DiscoverDvrCatalogInput) (bool, interfaces.DvrCatalogSnapshot, string, error) {
	if s.discoverDvrCatalogFn != nil {
		return s.discoverDvrCatalogFn(ctx, rctx, in)
	}
	panic("not used")
}

func (s liveEngineSpy) EnsureDvrSession(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.EnsureDvrSessionInput) (bool, interfaces.DvrSessionCheck, error) {
	if s.ensureDvrSessionFn != nil {
		return s.ensureDvrSessionFn(ctx, rctx, in)
	}
	return true, interfaces.DvrSessionCheck{}, nil
}

func (s liveEngineSpy) StartLive(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartLiveInput) (bool, string, string, error) {
	if s.startLiveFn != nil {
		return s.startLiveFn(ctx, rctx, in)
	}
	return true, "", defaultLiveStreamID(in.Dvr.ID, in.CameraID), nil
}

func (s liveEngineSpy) StartLiveForSession(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StartLiveInput, _ uint64) (bool, string, string, error) {
	return s.StartLive(ctx, rctx, in)
}

func (s liveEngineSpy) StopLive(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StopLiveInput) (bool, string, error) {
	if s.stopLiveFn != nil {
		return s.stopLiveFn(ctx, rctx, in.CameraID)
	}
	return true, "stopped", nil
}

func (s liveEngineSpy) StopLiveIfIdle(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.StopLiveInput) (bool, string, error) {
	return s.StopLive(ctx, rctx, in)
}

func (liveEngineSpy) StartRecord(context.Context, requestcontext.RequestContext, interfaces.StartRecordInput) (bool, string, uint64, error) {
	panic("not used")
}

func (s liveEngineSpy) DownloadReplay(ctx context.Context, rctx requestcontext.RequestContext, in interfaces.DownloadReplayInput) (bool, string, uint64, error) {
	if s.downloadReplayFn != nil {
		return s.downloadReplayFn(ctx, rctx, in)
	}
	panic("not used")
}

type scopedLiveEngineSpy struct {
	liveEngineSpy
	route func(uint64) interfaces.EnginePort
}

func (s scopedLiveEngineSpy) RouteLiveBatch(dvrID uint64) interfaces.EnginePort {
	return s.route(dvrID)
}

func TestStartStreamsWithPreference(t *testing.T) {
	for _, tc := range []struct {
		name               string
		continuous, shared bool
		reject             string
		first, effective   camera.StreamType
		calls              int
	}{
		{"fresh sub", false, false, "", camera.StreamTypeSub, camera.StreamTypeSub, 1},
		{"continuous", true, false, "", camera.StreamTypeMain, camera.StreamTypeMain, 1},
		{"join", false, true, "", camera.StreamTypeMain, camera.StreamTypeMain, 1},
		{"fallback", false, false, "stream_start_failed", camera.StreamTypeSub, camera.StreamTypeMain, 2},
		{"capacity", false, false, "dvr_camera_producer_limit_reached", camera.StreamTypeSub, "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []camera.StreamType
			var patch livestreamsessionrepo.StreamStatePatch
			cam := camera.Camera{ID: 10, DvrID: 1, Status: camera.CameraStatusActive, StreamType: camera.StreamTypeMain, StreamingEnabled: true, ContinuousStreamEnabled: tc.continuous}
			repo := liveStreamSessionRepoSpy{
				countFn: func(context.Context, requestcontext.RequestContext, uint64) (uint32, error) {
					if tc.shared {
						return 1, nil
					}
					return 0, nil
				},
				createFn: func(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, string, uint32) (livestreamsessionentity.LiveStreamSession, error) {
					return livestreamsessionentity.LiveStreamSession{ID: 55, CameraID: 10, DvrID: 1, StreamID: "camera-1-10"}, nil
				},
				updateStateFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64, p livestreamsessionrepo.StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error) {
					patch = p
					return livestreamsessionentity.LiveStreamSession{ID: 55, EffectiveStreamType: p.EffectiveStreamType}, nil
				},
			}
			u := Usecase{
				Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1}}, Cameras: fakeCamerasRepo{cams: []camera.Camera{cam}}, LiveStreamSessions: repo,
				Engine: liveEngineSpy{startLiveFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.StartLiveInput) (bool, string, string, error) {
					calls = append(calls, in.StreamType)
					if len(calls) == 1 && tc.reject != "" {
						return false, tc.reject, "", nil
					}
					return true, "", "camera-1-10", nil
				}},
				GlobalTimeout: time.Second, PerCameraTimeout: time.Second,
			}
			out, err := u.StartStreamsWithPreference(context.Background(), requestcontext.RequestContext{}, 1, []uint64{10, 10}, camera.StreamTypeSub)
			if err != nil || len(calls) != tc.calls || calls[0] != tc.first || out[10].EffectiveStreamType != tc.effective || patch.EffectiveStreamType != tc.effective {
				t.Fatalf("calls=%v result=%+v patch=%+v err=%v", calls, out[10], patch, err)
			}
			if tc.calls == 2 && (calls[1] != cam.StreamType || patch.RequestedStreamType != tc.first || patch.Reason != "fallback_start_failed") {
				t.Fatalf("unexpected fallback: %v %+v", calls, patch)
			}
		})
	}
	if _, err := (Usecase{}).StartStreamsWithPreference(context.Background(), requestcontext.RequestContext{}, 1, []uint64{10}, "other"); !errors.Is(err, interfaces.ErrInvalidArgument) {
		t.Fatalf("invalid profile: %v", err)
	}
}

func TestGridSwitchPreservesOtherConsumers(t *testing.T) {
	for _, tc := range []struct {
		continuous bool
		message    string
	}{
		{true, "blocked_by_continuous_stream"}, {false, "blocked_by_shared_stream"},
	} {
		u := Usecase{
			GlobalTimeout: time.Second, Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1}},
			Cameras: fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Status: camera.CameraStatusActive, StreamingEnabled: true, ContinuousStreamEnabled: tc.continuous}}},
			LiveStreamSessions: liveStreamSessionRepoSpy{
				getFn: func(context.Context, requestcontext.RequestContext, uint64) (livestreamsessionentity.LiveStreamSession, error) {
					return livestreamsessionentity.LiveStreamSession{ID: 55, CameraID: 10, DvrID: 1, EffectiveStreamType: camera.StreamTypeMain}, nil
				},
				countFn: func(context.Context, requestcontext.RequestContext, uint64) (uint32, error) { return 2, nil },
			},
			Engine: liveEngineSpy{startLiveFn: func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (bool, string, string, error) {
				t.Fatal("unexpected producer replacement")
				return false, "", "", nil
			}},
		}
		out, err := u.SwitchLiveStream(context.Background(), requestcontext.RequestContext{}, 55, 10, camera.StreamTypeSub, "auto_grid")
		if err != nil || out.Switched || out.EffectiveStreamType != camera.StreamTypeMain || out.Message != tc.message {
			t.Fatalf("unexpected result: %+v %v", out, err)
		}
	}
}

func TestStartStreams_CreatesSessionAndReturnsSessionID(t *testing.T) {
	sessionRepo := liveStreamSessionRepoSpy{
		createFn: func(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error) {
			if dvrID != 1 || cameraID != 10 || userID != 77 {
				t.Fatalf("unexpected create args: dvr=%d camera=%d user=%d", dvrID, cameraID, userID)
			}
			if streamID != "camera-1-10" {
				t.Fatalf("streamID=%q", streamID)
			}
			if ttlSeconds != 90 {
				t.Fatalf("ttl=%d want 90", ttlSeconds)
			}
			return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: dvrID, CameraID: cameraID, UserID: userID, StreamID: streamID}, nil
		},
	}

	u := Usecase{
		Dvrs:               fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, IPAddress: "127.0.0.1"}},
		Cameras:            fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Channel: 1, Status: camera.CameraStatusActive, StreamingEnabled: true}}},
		LiveStreamSessions: sessionRepo,
		Engine: scopedLiveEngineSpy{
			liveEngineSpy: liveEngineSpy{
				ensureDvrSessionFn: func(context.Context, requestcontext.RequestContext, interfaces.EnsureDvrSessionInput) (bool, interfaces.DvrSessionCheck, error) {
					t.Error("used the unscoped engine for the live batch")
					return false, interfaces.DvrSessionCheck{}, nil
				},
			},
			route: func(dvrID uint64) interfaces.EnginePort {
				if dvrID != 1 {
					t.Errorf("routed batch for DVR %d, want 1", dvrID)
				}
				return liveEngineSpy{}
			},
		},
		PerCameraTimeout:            time.Second,
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.StartStreams(context.Background(), requestcontext.RequestContext{UserID: 77}, 1, []uint64{10})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	res := out[10]
	if res.Status != "started" {
		t.Fatalf("status=%q", res.Status)
	}
	if res.SessionID != 55 {
		t.Fatalf("session_id=%d want 55", res.SessionID)
	}
}

func TestStartStreams_ReturnsErrorWhenStreamStatePersistenceFails(t *testing.T) {
	persistErr := errors.New("persist failed")
	deleted := false
	stopped := false
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sessionRepo := liveStreamSessionRepoSpy{
		createFn: func(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
			return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: dvrID, CameraID: cameraID, UserID: userID, StreamID: streamID}, nil
		},
		updateStateFn: func(context.Context, requestcontext.RequestContext, uint64, livestreamsessionrepo.StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error) {
			cancel()
			return livestreamsessionentity.LiveStreamSession{}, persistErr
		},
		deleteFn: func(ctx context.Context, _ requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
			if ctx.Err() != nil {
				t.Fatalf("cleanup delete context should not inherit failed request cancellation: %v", ctx.Err())
			}
			if sessionID != 55 {
				t.Fatalf("session_id=%d want 55", sessionID)
			}
			deleted = true
			return livestreamsessionentity.DeleteResult{Deleted: true}, nil
		},
	}

	u := Usecase{
		Dvrs:               fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, IPAddress: "127.0.0.1"}},
		Cameras:            fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Channel: 1, StreamType: camera.StreamTypeMain, Status: camera.CameraStatusActive, StreamingEnabled: true}}},
		LiveStreamSessions: sessionRepo,
		Engine: liveEngineSpy{stopLiveFn: func(ctx context.Context, _ requestcontext.RequestContext, cameraID uint64) (bool, string, error) {
			if ctx.Err() != nil {
				t.Fatalf("cleanup stop context should not inherit failed request cancellation: %v", ctx.Err())
			}
			if cameraID != 10 {
				t.Fatalf("camera_id=%d want 10", cameraID)
			}
			stopped = true
			return true, "stopped", nil
		}},
		PerCameraTimeout:            time.Second,
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.StartStreams(ctx, requestcontext.RequestContext{UserID: 77}, 1, []uint64{10})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	res := out[10]
	if res.Status != "error" || res.Message != persistErr.Error() {
		t.Fatalf("result=%+v want persistence error", res)
	}
	if res.SessionID != 0 {
		t.Fatalf("session_id=%d want 0 when persistence fails", res.SessionID)
	}
	if !deleted {
		t.Fatalf("expected failed session to be deleted")
	}
	if !stopped {
		t.Fatalf("expected producer to be stopped after failed fresh live start")
	}
}

func TestStartStreams_DoesNotStopProducerWhenCleanupFindsActiveSession(t *testing.T) {
	persistErr := errors.New("persist failed")
	countCalls := 0
	deleted := false
	sessionRepo := liveStreamSessionRepoSpy{
		countFn: func(_ context.Context, _ requestcontext.RequestContext, cameraID uint64) (uint32, error) {
			if cameraID != 10 {
				t.Fatalf("camera_id=%d want 10", cameraID)
			}
			countCalls++
			if countCalls == 1 {
				return 0, nil
			}
			return 1, nil
		},
		createFn: func(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
			return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: dvrID, CameraID: cameraID, UserID: userID, StreamID: streamID}, nil
		},
		updateStateFn: func(context.Context, requestcontext.RequestContext, uint64, livestreamsessionrepo.StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error) {
			return livestreamsessionentity.LiveStreamSession{}, persistErr
		},
		deleteFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
			if sessionID != 55 {
				t.Fatalf("session_id=%d want 55", sessionID)
			}
			deleted = true
			return livestreamsessionentity.DeleteResult{Deleted: true}, nil
		},
	}

	u := Usecase{
		Dvrs:               fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, IPAddress: "127.0.0.1"}},
		Cameras:            fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Channel: 1, StreamType: camera.StreamTypeMain, Status: camera.CameraStatusActive, StreamingEnabled: true}}},
		LiveStreamSessions: sessionRepo,
		Engine: liveEngineSpy{stopLiveFn: func(context.Context, requestcontext.RequestContext, uint64) (bool, string, error) {
			t.Fatalf("did not expect StopLive while another session is active")
			return false, "", nil
		}},
		PerCameraTimeout:            time.Second,
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.StartStreams(context.Background(), requestcontext.RequestContext{UserID: 77}, 1, []uint64{10})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got := out[10]; got.Status != "error" || got.Message != persistErr.Error() {
		t.Fatalf("result=%+v want persistence error", got)
	}
	if !deleted {
		t.Fatalf("expected failed session to be deleted")
	}
	if countCalls != 2 {
		t.Fatalf("countCalls=%d want 2", countCalls)
	}
}

func TestStartStreams_CleansSessionWithCompensationWhenEngineReturnsError(t *testing.T) {
	engineErr := errors.New("engine timeout")
	deleted := false
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sessionRepo := liveStreamSessionRepoSpy{
		createFn: func(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
			return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: dvrID, CameraID: cameraID, UserID: userID, StreamID: streamID}, nil
		},
		deleteFn: func(ctx context.Context, _ requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
			if ctx.Err() != nil {
				t.Fatalf("pre-accept cleanup context should not inherit failed request cancellation: %v", ctx.Err())
			}
			if sessionID != 55 {
				t.Fatalf("session_id=%d want 55", sessionID)
			}
			deleted = true
			return livestreamsessionentity.DeleteResult{Deleted: true}, nil
		},
	}

	u := Usecase{
		Dvrs:               fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, IPAddress: "127.0.0.1"}},
		Cameras:            fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Channel: 1, StreamType: camera.StreamTypeMain, Status: camera.CameraStatusActive, StreamingEnabled: true}}},
		LiveStreamSessions: sessionRepo,
		Engine: liveEngineSpy{startLiveFn: func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (bool, string, string, error) {
			cancel()
			return false, "", "", engineErr
		}},
		PerCameraTimeout:            time.Second,
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.StartStreams(ctx, requestcontext.RequestContext{UserID: 77}, 1, []uint64{10})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got := out[10]; got.Status != "error" || got.Message != engineErr.Error() {
		t.Fatalf("result=%+v want engine error", got)
	}
	if !deleted {
		t.Fatalf("expected failed session to be deleted")
	}
}

func TestStartStreams_ConfirmsEngineWhenCameraAlreadyHasActiveSession(t *testing.T) {
	engineCalled := false
	sessionRepo := liveStreamSessionRepoSpy{
		countFn: func(_ context.Context, _ requestcontext.RequestContext, cameraID uint64) (uint32, error) {
			if cameraID != 10 {
				t.Fatalf("camera_id=%d want 10", cameraID)
			}
			return 1, nil
		},
		createFn: func(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error) {
			return livestreamsessionentity.LiveStreamSession{
				ID:       77,
				DvrID:    dvrID,
				CameraID: cameraID,
				UserID:   userID,
				StreamID: streamID,
			}, nil
		},
	}

	u := Usecase{
		Dvrs:               fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, IPAddress: "127.0.0.1"}},
		Cameras:            fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Channel: 1, Status: camera.CameraStatusActive, StreamingEnabled: true}}},
		LiveStreamSessions: sessionRepo,
		Engine: liveEngineSpy{startLiveFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.StartLiveInput) (bool, string, string, error) {
			engineCalled = true
			return true, "", defaultLiveStreamID(in.Dvr.ID, in.CameraID), nil
		}},
		PerCameraTimeout:            time.Second,
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.StartStreams(context.Background(), requestcontext.RequestContext{UserID: 77}, 1, []uint64{10})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !engineCalled {
		t.Fatalf("expected engine.StartLive to confirm join")
	}
	res := out[10]
	if res.Status != "started" {
		t.Fatalf("status=%q want started", res.Status)
	}
	if res.SessionID != 77 {
		t.Fatalf("session_id=%d want 77", res.SessionID)
	}
	if res.StreamID != "camera-1-10" {
		t.Fatalf("stream_id=%q want camera-1-10", res.StreamID)
	}
}

func TestStartStreams_ReturnsErrorWhenJoinActiveStatePersistenceFails(t *testing.T) {
	persistErr := errors.New("persist failed")
	deleted := false
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sessionRepo := liveStreamSessionRepoSpy{
		countFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64) (uint32, error) {
			return 1, nil
		},
		createFn: func(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
			return livestreamsessionentity.LiveStreamSession{ID: 77, DvrID: dvrID, CameraID: cameraID, UserID: userID, StreamID: streamID}, nil
		},
		updateStateFn: func(context.Context, requestcontext.RequestContext, uint64, livestreamsessionrepo.StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error) {
			cancel()
			return livestreamsessionentity.LiveStreamSession{}, persistErr
		},
		deleteFn: func(ctx context.Context, _ requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
			if ctx.Err() != nil {
				t.Fatalf("join-active cleanup context should not inherit failed request cancellation: %v", ctx.Err())
			}
			if sessionID != 77 {
				t.Fatalf("session_id=%d want 77", sessionID)
			}
			deleted = true
			return livestreamsessionentity.DeleteResult{Deleted: true}, nil
		},
	}

	u := Usecase{
		Dvrs:                        fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, IPAddress: "127.0.0.1"}},
		Cameras:                     fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Channel: 1, StreamType: camera.StreamTypeMain, Status: camera.CameraStatusActive, StreamingEnabled: true}}},
		LiveStreamSessions:          sessionRepo,
		Engine:                      liveEngineSpy{},
		PerCameraTimeout:            time.Second,
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.StartStreams(ctx, requestcontext.RequestContext{UserID: 77}, 1, []uint64{10})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !deleted {
		t.Fatalf("expected temporary live session to be deleted")
	}
	res := out[10]
	if res.Status != "error" || res.Message != persistErr.Error() {
		t.Fatalf("result=%+v want persistence error", res)
	}
}

func TestUpdateActiveLiveSessionsStreamState_PaginatesAllActiveSessions(t *testing.T) {
	updatedIDs := []uint64{}
	sessionRepo := liveStreamSessionRepoSpy{
		listFn: func(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, filter livestreamsessionrepo.ListFilter) ([]livestreamsessionentity.LiveStreamSession, pagination.Meta, error) {
			if filter.CameraID != 10 || !filter.OnlyActive {
				t.Fatalf("unexpected filter: %+v", filter)
			}
			if p.PerPage != 100 {
				t.Fatalf("per_page=%d want 100", p.PerPage)
			}
			sessions := []livestreamsessionentity.LiveStreamSession{}
			switch p.Page {
			case 1:
				for id := uint64(1); id <= 100; id++ {
					sessions = append(sessions, livestreamsessionentity.LiveStreamSession{ID: id, DvrID: 1, CameraID: 10, StreamID: "camera-1-10"})
				}
			case 2:
				sessions = append(sessions, livestreamsessionentity.LiveStreamSession{ID: 101, DvrID: 1, CameraID: 10, StreamID: "camera-1-10"})
			default:
				t.Fatalf("unexpected page=%d", p.Page)
			}
			return sessions, pagination.Meta{Page: p.Page, PerPage: p.PerPage, Total: 101}, nil
		},
		updateStateFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64, patch livestreamsessionrepo.StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error) {
			updatedIDs = append(updatedIDs, sessionID)
			return livestreamsessionentity.LiveStreamSession{ID: sessionID, RequestedStreamType: patch.RequestedStreamType, EffectiveStreamType: patch.EffectiveStreamType}, nil
		},
	}
	u := Usecase{LiveStreamSessions: sessionRepo}

	primary, err := u.updateActiveLiveSessionsStreamState(context.Background(), requestcontext.RequestContext{}, 10, 101, camera.StreamTypeSub, camera.StreamTypeSub, "manual")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(updatedIDs) != 101 {
		t.Fatalf("updated sessions=%d want 101", len(updatedIDs))
	}
	if primary.ID != 101 {
		t.Fatalf("primary.ID=%d want 101", primary.ID)
	}
}

func TestActiveEffectiveStreamTypeForCamera_IgnoresSessionsWithoutExplicitState(t *testing.T) {
	sessionRepo := liveStreamSessionRepoSpy{
		listFn: func(_ context.Context, _ requestcontext.RequestContext, _ pagination.Pagination, filter livestreamsessionrepo.ListFilter) ([]livestreamsessionentity.LiveStreamSession, pagination.Meta, error) {
			if filter.CameraID != 10 || !filter.OnlyActive {
				t.Fatalf("unexpected filter: %+v", filter)
			}
			return []livestreamsessionentity.LiveStreamSession{
				{ID: 55, DvrID: 1, CameraID: 10, StreamID: "camera-1-10"},
				{ID: 56, DvrID: 1, CameraID: 10, StreamID: "camera-1-10", RequestedStreamType: camera.StreamTypeSub},
			}, pagination.Meta{}, nil
		},
	}
	u := Usecase{LiveStreamSessions: sessionRepo}

	streamType, found, err := u.activeEffectiveStreamTypeForCamera(context.Background(), requestcontext.RequestContext{}, camera.Camera{ID: 10, StreamType: camera.StreamTypeSub})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !found {
		t.Fatalf("expected explicit stream type to be found")
	}
	if streamType != camera.StreamTypeSub {
		t.Fatalf("streamType=%q want sub", streamType)
	}
}

func TestActiveEffectiveStreamTypeForCamera_PaginatesUntilExplicitState(t *testing.T) {
	queriedPages := []uint32{}
	sessionRepo := liveStreamSessionRepoSpy{
		listFn: func(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, filter livestreamsessionrepo.ListFilter) ([]livestreamsessionentity.LiveStreamSession, pagination.Meta, error) {
			if filter.CameraID != 10 || !filter.OnlyActive {
				t.Fatalf("unexpected filter: %+v", filter)
			}
			if p.PerPage != 100 {
				t.Fatalf("per_page=%d want 100", p.PerPage)
			}
			queriedPages = append(queriedPages, p.Page)
			switch p.Page {
			case 1:
				sessions := make([]livestreamsessionentity.LiveStreamSession, 0, 100)
				for id := uint64(1); id <= 100; id++ {
					sessions = append(sessions, livestreamsessionentity.LiveStreamSession{ID: id, DvrID: 1, CameraID: 10, StreamID: "camera-1-10"})
				}
				return sessions, pagination.Meta{Page: p.Page, PerPage: p.PerPage, Total: 101}, nil
			case 2:
				return []livestreamsessionentity.LiveStreamSession{
					{ID: 101, DvrID: 1, CameraID: 10, StreamID: "camera-1-10", EffectiveStreamType: camera.StreamTypeSub},
				}, pagination.Meta{Page: p.Page, PerPage: p.PerPage, Total: 101}, nil
			default:
				t.Fatalf("unexpected page=%d", p.Page)
			}
			return nil, pagination.Meta{}, nil
		},
	}
	u := Usecase{LiveStreamSessions: sessionRepo}

	streamType, found, err := u.activeEffectiveStreamTypeForCamera(context.Background(), requestcontext.RequestContext{}, camera.Camera{ID: 10, StreamType: camera.StreamTypeMain})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !found {
		t.Fatalf("expected explicit stream type to be found")
	}
	if streamType != camera.StreamTypeSub {
		t.Fatalf("streamType=%q want sub", streamType)
	}
	if len(queriedPages) != 2 || queriedPages[0] != 1 || queriedPages[1] != 2 {
		t.Fatalf("queriedPages=%v want [1 2]", queriedPages)
	}
}

func TestStartStreams_UsesDedicatedLiveStartTimeout(t *testing.T) {
	sessionRepo := liveStreamSessionRepoSpy{
		createFn: func(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, streamID string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error) {
			return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: dvrID, CameraID: cameraID, UserID: userID, StreamID: streamID}, nil
		},
		deleteFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
			return livestreamsessionentity.DeleteResult{Deleted: true}, nil
		},
	}

	u := Usecase{
		Dvrs:               fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, IPAddress: "127.0.0.1"}},
		Cameras:            fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Channel: 1, Status: camera.CameraStatusActive, StreamingEnabled: true}}},
		LiveStreamSessions: sessionRepo,
		Engine: liveEngineSpy{startLiveFn: func(ctx context.Context, _ requestcontext.RequestContext, _ interfaces.StartLiveInput) (bool, string, string, error) {
			<-ctx.Done()
			return false, "", "", ctx.Err()
		}},
		PerCameraTimeout:            time.Second,
		GlobalTimeout:               time.Second,
		LiveStartTimeout:            25 * time.Millisecond,
		LiveStreamSessionTTLSeconds: 90,
	}

	startedAt := time.Now()
	out, err := u.StartStreams(context.Background(), requestcontext.RequestContext{UserID: 77}, 1, []uint64{10})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if elapsed := time.Since(startedAt); elapsed >= 250*time.Millisecond {
		t.Fatalf("expected dedicated live start timeout to fail fast, elapsed=%v", elapsed)
	}
	if got := out[10].Message; got != context.DeadlineExceeded.Error() {
		t.Fatalf("message=%q want %q", got, context.DeadlineExceeded.Error())
	}
}

func TestStartStreams_PrecheckFailureShortCircuitsBatch(t *testing.T) {
	startLiveCalled := false
	u := Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, IPAddress: "127.0.0.1"}},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{
			{ID: 10, DvrID: 1, Channel: 1, Status: camera.CameraStatusActive, StreamingEnabled: true},
			{ID: 11, DvrID: 1, Channel: 2, Status: camera.CameraStatusActive, StreamingEnabled: true},
			{ID: 12, DvrID: 1, Channel: 3, Status: camera.CameraStatusOffline, StreamingEnabled: true},
		}},
		LiveStreamSessions: liveStreamSessionRepoSpy{},
		Engine: liveEngineSpy{
			ensureDvrSessionFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.EnsureDvrSessionInput) (bool, interfaces.DvrSessionCheck, error) {
				if in.Dvr.ID != 1 {
					t.Fatalf("unexpected dvr id: %d", in.Dvr.ID)
				}
				return false, interfaces.DvrSessionCheck{
					Message:     "dvr_login_password_invalid",
					SDKError:    113,
					ErrorDetail: "login rejected by sdk",
				}, nil
			},
			startLiveFn: func(_ context.Context, _ requestcontext.RequestContext, _ interfaces.StartLiveInput) (bool, string, string, error) {
				startLiveCalled = true
				return true, "", "unexpected", nil
			},
		},
		PerCameraTimeout: time.Second,
		GlobalTimeout:    time.Second,
	}

	out, err := u.StartStreams(context.Background(), requestcontext.RequestContext{UserID: 77}, 1, []uint64{10, 11, 12})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if startLiveCalled {
		t.Fatalf("did not expect engine.StartLive after DVR precheck failure")
	}
	if got := out[10]; got.Status != "error" || got.Message != "dvr_login_password_invalid" {
		t.Fatalf("camera 10 result=%+v", got)
	}
	if got := out[11]; got.Status != "error" || got.Message != "dvr_login_password_invalid" {
		t.Fatalf("camera 11 result=%+v", got)
	}
	if got := out[12]; got.Status != "skipped" || got.Message != "camera_offline" {
		t.Fatalf("camera 12 result=%+v", got)
	}
}

func TestStopStreamSession_StopsProducerWhenLastSessionAndNotContinuous(t *testing.T) {
	stopped := false
	u := Usecase{
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Status: camera.CameraStatusActive, ContinuousStreamEnabled: false}}},
		LiveStreamSessions: liveStreamSessionRepoSpy{
			deleteFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
				return livestreamsessionentity.DeleteResult{
					Deleted: true,
					Session: livestreamsessionentity.LiveStreamSession{ID: sessionID, DvrID: 1, CameraID: 10},
				}, nil
			},
			countFn: func(_ context.Context, _ requestcontext.RequestContext, cameraID uint64) (uint32, error) {
				return 0, nil
			},
		},
		Engine: liveEngineSpy{
			stopLiveFn: func(_ context.Context, _ requestcontext.RequestContext, cameraID uint64) (bool, string, error) {
				stopped = true
				if cameraID != 10 {
					t.Fatalf("camera_id=%d want 10", cameraID)
				}
				return true, "stopped", nil
			},
		},
		GlobalTimeout: time.Second,
	}

	out, err := u.StopStreamSession(context.Background(), requestcontext.RequestContext{}, 55)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !stopped {
		t.Fatalf("expected stop live")
	}
	if out.ProducerAction != "stopped" {
		t.Fatalf("producer_action=%q want stopped", out.ProducerAction)
	}
}

func TestStopStreamSession_KeepsProducerWhenContinuousFlagEnabled(t *testing.T) {
	stopped := false
	u := Usecase{
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Status: camera.CameraStatusActive, ContinuousStreamEnabled: true}}},
		LiveStreamSessions: liveStreamSessionRepoSpy{
			deleteFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
				return livestreamsessionentity.DeleteResult{
					Deleted: true,
					Session: livestreamsessionentity.LiveStreamSession{ID: sessionID, DvrID: 1, CameraID: 10},
				}, nil
			},
			countFn: func(_ context.Context, _ requestcontext.RequestContext, cameraID uint64) (uint32, error) {
				return 0, nil
			},
		},
		Engine: liveEngineSpy{
			stopLiveFn: func(_ context.Context, _ requestcontext.RequestContext, cameraID uint64) (bool, string, error) {
				stopped = true
				return true, "stopped", nil
			},
		},
		GlobalTimeout: time.Second,
	}

	out, err := u.StopStreamSession(context.Background(), requestcontext.RequestContext{}, 55)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if stopped {
		t.Fatalf("did not expect stop live")
	}
	if out.ProducerAction != "kept_alive" {
		t.Fatalf("producer_action=%q want kept_alive", out.ProducerAction)
	}
}

func TestCleanupExpiredStreamSessions_StopsNonContinuousCameraWithoutActiveSessions(t *testing.T) {
	stopped := false
	u := Usecase{
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Status: camera.CameraStatusActive, ContinuousStreamEnabled: false}}},
		LiveStreamSessions: liveStreamSessionRepoSpy{
			listExpiredFn: func(_ context.Context, _ requestcontext.RequestContext, limit uint32) ([]livestreamsessionentity.LiveStreamSession, error) {
				if limit != 100 {
					t.Fatalf("limit=%d want 100", limit)
				}
				return []livestreamsessionentity.LiveStreamSession{{ID: 55, DvrID: 1, CameraID: 10}}, nil
			},
			deleteExpiredFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
				return livestreamsessionentity.DeleteResult{
					Deleted: true,
					Session: livestreamsessionentity.LiveStreamSession{ID: sessionID, DvrID: 1, CameraID: 10},
				}, nil
			},
			countFn: func(_ context.Context, _ requestcontext.RequestContext, cameraID uint64) (uint32, error) {
				return 0, nil
			},
		},
		Engine: liveEngineSpy{
			stopLiveFn: func(_ context.Context, _ requestcontext.RequestContext, cameraID uint64) (bool, string, error) {
				stopped = true
				if cameraID != 10 {
					t.Fatalf("camera_id=%d want 10", cameraID)
				}
				return true, "stopped", nil
			},
		},
		GlobalTimeout: time.Second,
	}

	out, err := u.CleanupExpiredStreamSessions(context.Background(), requestcontext.RequestContext{}, 100)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !stopped {
		t.Fatalf("expected stop live")
	}
	if out.ExpiredSessions != 1 || out.DeletedSessions != 1 || out.StoppedCameras != 1 {
		t.Fatalf("unexpected out=%+v", out)
	}
}

func TestCleanupExpiredStreamSessions_KeepsContinuousCameraAlive(t *testing.T) {
	stopped := false
	u := Usecase{
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Status: camera.CameraStatusActive, ContinuousStreamEnabled: true}}},
		LiveStreamSessions: liveStreamSessionRepoSpy{
			listExpiredFn: func(_ context.Context, _ requestcontext.RequestContext, limit uint32) ([]livestreamsessionentity.LiveStreamSession, error) {
				return []livestreamsessionentity.LiveStreamSession{{ID: 55, DvrID: 1, CameraID: 10}}, nil
			},
			deleteFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
				return livestreamsessionentity.DeleteResult{
					Deleted: true,
					Session: livestreamsessionentity.LiveStreamSession{ID: sessionID, DvrID: 1, CameraID: 10},
				}, nil
			},
			countFn: func(_ context.Context, _ requestcontext.RequestContext, cameraID uint64) (uint32, error) {
				return 0, nil
			},
		},
		Engine: liveEngineSpy{
			stopLiveFn: func(_ context.Context, _ requestcontext.RequestContext, cameraID uint64) (bool, string, error) {
				stopped = true
				return true, "stopped", nil
			},
		},
		GlobalTimeout: time.Second,
	}

	out, err := u.CleanupExpiredStreamSessions(context.Background(), requestcontext.RequestContext{}, 100)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if stopped {
		t.Fatalf("did not expect stop live")
	}
	if out.StoppedCameras != 0 {
		t.Fatalf("stopped_cameras=%d want 0", out.StoppedCameras)
	}
}

func TestRecoverStreamSession_RestartsProducerAndUpdatesStreamID(t *testing.T) {
	engineCalled := false
	sessionRepo := liveStreamSessionRepoSpy{
		renewFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64, streamID *string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error) {
			if sessionID != 55 {
				t.Fatalf("session_id=%d want 55", sessionID)
			}
			if ttlSeconds != 90 {
				t.Fatalf("ttl=%d want 90", ttlSeconds)
			}
			if streamID == nil {
				return livestreamsessionentity.LiveStreamSession{
					ID:       sessionID,
					DvrID:    1,
					CameraID: 10,
					UserID:   77,
					StreamID: "camera-1-10",
				}, nil
			}
			if *streamID != "camera-1-10-recovered" {
				t.Fatalf("stream_id=%q want camera-1-10-recovered", *streamID)
			}
			return livestreamsessionentity.LiveStreamSession{
				ID:       sessionID,
				DvrID:    1,
				CameraID: 10,
				UserID:   77,
				StreamID: *streamID,
			}, nil
		},
	}

	u := Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, IPAddress: "127.0.0.1", Status: dvr.DvrStatusActive}},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{
			ID:               10,
			DvrID:            1,
			Channel:          1,
			Status:           camera.CameraStatusActive,
			StreamingEnabled: true,
		}}},
		LiveStreamSessions: sessionRepo,
		Engine: liveEngineSpy{startLiveFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.StartLiveInput) (bool, string, string, error) {
			engineCalled = true
			if in.CameraID != 10 {
				t.Fatalf("camera_id=%d want 10", in.CameraID)
			}
			return true, "", "camera-1-10-recovered", nil
		}},
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.RecoverStreamSession(context.Background(), requestcontext.RequestContext{UserID: 77}, 55, nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !engineCalled {
		t.Fatalf("expected engine.StartLive")
	}
	if !out.Recovered {
		t.Fatalf("recovered=%v want true", out.Recovered)
	}
	if out.Message != "recovered" {
		t.Fatalf("message=%q want recovered", out.Message)
	}
	if out.Session.StreamID != "camera-1-10-recovered" {
		t.Fatalf("stream_id=%q want camera-1-10-recovered", out.Session.StreamID)
	}
}

func TestRecoverStreamSession_ReturnsNonRecoveredWhenCameraOffline(t *testing.T) {
	engineCalled := false
	u := Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, IPAddress: "127.0.0.1", Status: dvr.DvrStatusActive}},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{
			ID:               10,
			DvrID:            1,
			Channel:          1,
			Status:           camera.CameraStatusOffline,
			StreamingEnabled: true,
		}}},
		LiveStreamSessions: liveStreamSessionRepoSpy{
			renewFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64, streamID *string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error) {
				return livestreamsessionentity.LiveStreamSession{
					ID:       sessionID,
					DvrID:    1,
					CameraID: 10,
					UserID:   77,
					StreamID: "camera-1-10",
				}, nil
			},
		},
		Engine: liveEngineSpy{startLiveFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.StartLiveInput) (bool, string, string, error) {
			engineCalled = true
			return true, "", defaultLiveStreamID(in.Dvr.ID, in.CameraID), nil
		}},
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.RecoverStreamSession(context.Background(), requestcontext.RequestContext{UserID: 77}, 55, nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if engineCalled {
		t.Fatalf("did not expect engine.StartLive")
	}
	if out.Recovered {
		t.Fatalf("recovered=%v want false", out.Recovered)
	}
	if out.Message != "camera_offline" {
		t.Fatalf("message=%q want camera_offline", out.Message)
	}
}

var _ livestreamsessionrepo.Repository = liveStreamSessionRepoSpy{}
