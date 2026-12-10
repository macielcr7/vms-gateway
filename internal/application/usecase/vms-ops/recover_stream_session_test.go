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
	livestreamsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_stream_session"
)

func TestRecoverStreamSession_Unavailable(t *testing.T) {
	_, err := (Usecase{}).RecoverStreamSession(context.Background(), requestcontext.RequestContext{}, 1, nil)
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestRecoverStreamSession_UpdatesStreamIDWhenEngineReturnsDifferentID(t *testing.T) {
	renewCalls := 0
	sessionRepo := liveStreamSessionRepoSpy{
		renewFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64, streamID *string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error) {
			renewCalls++
			if sessionID != 55 {
				t.Fatalf("sessionID=%d", sessionID)
			}
			if ttlSeconds != 90 {
				t.Fatalf("ttl=%d", ttlSeconds)
			}
			switch renewCalls {
			case 1:
				if streamID != nil {
					t.Fatalf("expected nil streamID on first renew")
				}
				return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: 1, CameraID: 10, UserID: 7, StreamID: "stream-old"}, nil
			case 2:
				if streamID == nil || *streamID != "stream-new" {
					t.Fatalf("streamID=%v", streamID)
				}
				return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: 1, CameraID: 10, UserID: 7, StreamID: "stream-new"}, nil
			default:
				t.Fatalf("unexpected renew call %d", renewCalls)
				return livestreamsessionentity.LiveStreamSession{}, nil
			}
		},
	}

	u := Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, Status: dvr.DvrStatusActive}},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{
			ID:               10,
			DvrID:            1,
			Channel:          4,
			StreamType:       camera.StreamTypeSub,
			Status:           camera.CameraStatusActive,
			StreamingEnabled: true,
		}}},
		LiveStreamSessions: sessionRepo,
		Engine: liveEngineSpy{startLiveFn: func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (bool, string, string, error) {
			return true, "", "stream-new", nil
		}},
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.RecoverStreamSession(context.Background(), requestcontext.RequestContext{}, 55, nil)
	if err != nil {
		t.Fatalf("RecoverStreamSession error: %v", err)
	}
	if !out.Recovered || out.Message != "recovered" {
		t.Fatalf("out=%+v", out)
	}
	if out.Session.StreamID != "stream-new" {
		t.Fatalf("streamID=%q", out.Session.StreamID)
	}
	if renewCalls != 2 {
		t.Fatalf("renewCalls=%d", renewCalls)
	}
}

func TestRecoverStreamSession_ReturnsErrorWhenStatePersistenceFails(t *testing.T) {
	persistErr := errors.New("persist failed")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	updateCalls := 0
	stopped := false
	u := Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, Status: dvr.DvrStatusActive}},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{
			ID:               10,
			DvrID:            1,
			Channel:          4,
			StreamType:       camera.StreamTypeSub,
			Status:           camera.CameraStatusActive,
			StreamingEnabled: true,
		}}},
		LiveStreamSessions: liveStreamSessionRepoSpy{
			renewFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64, _ *string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
				return livestreamsessionentity.LiveStreamSession{ID: sessionID, DvrID: 1, CameraID: 10, UserID: 7, StreamID: "stream-current"}, nil
			},
			updateStateFn: func(ctx context.Context, _ requestcontext.RequestContext, sessionID uint64, patch livestreamsessionrepo.StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error) {
				updateCalls++
				if updateCalls == 1 {
					cancel()
					return livestreamsessionentity.LiveStreamSession{}, persistErr
				}
				if ctx.Err() != nil {
					t.Fatalf("recover rollback context should not inherit failed request cancellation: %v", ctx.Err())
				}
				if patch.Reason != "recover_rollback" {
					t.Fatalf("rollback reason=%q want recover_rollback", patch.Reason)
				}
				return livestreamsessionentity.LiveStreamSession{ID: sessionID, DvrID: 1, CameraID: 10, UserID: 7, StreamID: "stream-current", RequestedStreamType: patch.RequestedStreamType, EffectiveStreamType: patch.EffectiveStreamType}, nil
			},
			countFn: func(ctx context.Context, _ requestcontext.RequestContext, cameraID uint64) (uint32, error) {
				if ctx.Err() != nil {
					t.Fatalf("recover cleanup count context should not inherit failed request cancellation: %v", ctx.Err())
				}
				if cameraID != 10 {
					t.Fatalf("camera_id=%d want 10", cameraID)
				}
				return 1, nil
			},
		},
		Engine: liveEngineSpy{
			startLiveFn: func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (bool, string, string, error) {
				return true, "", "stream-current", nil
			},
			stopLiveFn: func(ctx context.Context, _ requestcontext.RequestContext, cameraID uint64) (bool, string, error) {
				if ctx.Err() != nil {
					t.Fatalf("recover cleanup stop context should not inherit failed request cancellation: %v", ctx.Err())
				}
				if cameraID != 10 {
					t.Fatalf("camera_id=%d want 10", cameraID)
				}
				stopped = true
				return true, "stopped", nil
			},
		},
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.RecoverStreamSession(ctx, requestcontext.RequestContext{}, 55, nil)
	if !errors.Is(err, persistErr) {
		t.Fatalf("err=%v want %v", err, persistErr)
	}
	if out.Recovered {
		t.Fatalf("did not expect recovered success when persistence fails")
	}
	if updateCalls != 2 {
		t.Fatalf("updateCalls=%d want 2", updateCalls)
	}
	if !stopped {
		t.Fatalf("expected producer cleanup after recover persistence failure")
	}
}

func TestRecoverStreamSession_DoesNotStopAlreadyStartedProducerAfterPersistenceFailure(t *testing.T) {
	persistErr := errors.New("persist failed")
	updateCalls := 0
	u := Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, Status: dvr.DvrStatusActive}},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{
			ID:               10,
			DvrID:            1,
			Channel:          4,
			StreamType:       camera.StreamTypeSub,
			Status:           camera.CameraStatusActive,
			StreamingEnabled: true,
		}}},
		LiveStreamSessions: liveStreamSessionRepoSpy{
			renewFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64, _ *string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
				return livestreamsessionentity.LiveStreamSession{ID: sessionID, DvrID: 1, CameraID: 10, UserID: 7, StreamID: "stream-current"}, nil
			},
			updateStateFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64, patch livestreamsessionrepo.StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error) {
				updateCalls++
				if updateCalls == 1 {
					return livestreamsessionentity.LiveStreamSession{}, persistErr
				}
				if patch.Reason != "recover_rollback" {
					t.Fatalf("rollback reason=%q want recover_rollback", patch.Reason)
				}
				return livestreamsessionentity.LiveStreamSession{ID: sessionID, DvrID: 1, CameraID: 10, UserID: 7, StreamID: "stream-current", RequestedStreamType: patch.RequestedStreamType, EffectiveStreamType: patch.EffectiveStreamType}, nil
			},
			countFn: func(context.Context, requestcontext.RequestContext, uint64) (uint32, error) {
				t.Fatalf("did not expect active session count for already_started recover")
				return 0, nil
			},
		},
		Engine: liveEngineSpy{
			startLiveFn: func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (bool, string, string, error) {
				return true, "already_started", "stream-current", nil
			},
			stopLiveFn: func(context.Context, requestcontext.RequestContext, uint64) (bool, string, error) {
				t.Fatalf("did not expect StopLive for already_started recover")
				return false, "", nil
			},
		},
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.RecoverStreamSession(context.Background(), requestcontext.RequestContext{}, 55, nil)
	if !errors.Is(err, persistErr) {
		t.Fatalf("err=%v want %v", err, persistErr)
	}
	if out.Recovered {
		t.Fatalf("did not expect recovered success when persistence fails")
	}
	if updateCalls != 2 {
		t.Fatalf("updateCalls=%d want 2", updateCalls)
	}
}

func TestRecoverStreamSession_CameraOfflineEmitsAlert(t *testing.T) {
	alerts := &availabilityAlertRepoSpy{}
	u := Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, Status: dvr.DvrStatusActive}},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{
			ID:               10,
			DvrID:            1,
			Status:           camera.CameraStatusOffline,
			StreamingEnabled: true,
		}}},
		Alerts: alerts,
		LiveStreamSessions: liveStreamSessionRepoSpy{
			renewFn: func(context.Context, requestcontext.RequestContext, uint64, *string, uint32) (livestreamsessionentity.LiveStreamSession, error) {
				return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: 1, CameraID: 10, UserID: 7, StreamID: "stream-old"}, nil
			},
		},
		Engine:        liveEngineSpy{},
		GlobalTimeout: time.Second,
	}

	out, err := u.RecoverStreamSession(context.Background(), requestcontext.RequestContext{}, 55, nil)
	if err != nil {
		t.Fatalf("RecoverStreamSession error: %v", err)
	}
	if out.Recovered {
		t.Fatalf("expected not recovered")
	}
	if out.Message != "camera_offline" {
		t.Fatalf("message=%q", out.Message)
	}
	if len(alerts.inputs) != 1 || alerts.inputs[0].AlertType != "CAMERA_OFFLINE" {
		t.Fatalf("alerts=%+v", alerts.inputs)
	}
}
