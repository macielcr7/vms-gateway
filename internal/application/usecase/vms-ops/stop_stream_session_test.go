package vmsops

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
)

func TestStopStreamSession_ReturnsNotFoundWhenSessionWasNotDeleted(t *testing.T) {
	u := Usecase{
		Cameras: fakeCamerasRepo{},
		LiveStreamSessions: liveStreamSessionRepoSpy{
			deleteFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
				return livestreamsessionentity.DeleteResult{Deleted: false}, nil
			},
		},
		Engine:        liveEngineSpy{},
		GlobalTimeout: time.Second,
	}

	_, err := u.StopStreamSession(context.Background(), requestcontext.RequestContext{}, 55)
	if err != interfaces.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestStopStreamSession_ReturnsStopFailedWhenEngineRejects(t *testing.T) {
	u := Usecase{
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Status: camera.CameraStatusActive}}},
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
				return false, "not_stopped_by_engine", nil
			},
		},
		GlobalTimeout: time.Second,
	}

	out, err := u.StopStreamSession(context.Background(), requestcontext.RequestContext{}, 55)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if out.ProducerAction != "stop_failed" || out.Message != "not_stopped_by_engine" {
		t.Fatalf("out=%+v", out)
	}
}
