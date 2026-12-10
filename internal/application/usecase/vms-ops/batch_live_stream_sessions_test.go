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

func TestBatchHeartbeatStreamSessions_ReturnsPerSessionResults(t *testing.T) {
	streamID := "camera-1-10"
	u := Usecase{
		LiveStreamSessions: liveStreamSessionRepoSpy{
			renewFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64, streamIDArg *string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error) {
				if ttlSeconds != 90 {
					t.Fatalf("ttl=%d want 90", ttlSeconds)
				}
				if sessionID == 55 {
					return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: 1, CameraID: 10, StreamID: *streamIDArg}, nil
				}
				return livestreamsessionentity.LiveStreamSession{}, interfaces.ErrNotFound
			},
		},
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.BatchHeartbeatStreamSessions(context.Background(), requestcontext.RequestContext{}, []BatchHeartbeatStreamSessionItem{
		{SessionID: 55, StreamID: &streamID},
		{SessionID: 99},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if out[55].Status != "ok" || out[55].Session.ID != 55 {
		t.Fatalf("unexpected success item: %+v", out[55])
	}
	if out[99].Status != "error" || out[99].Message != "not_found" {
		t.Fatalf("unexpected error item: %+v", out[99])
	}
}

func TestBatchStopStreamSessions_ReturnsPerSessionResults(t *testing.T) {
	u := Usecase{
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Status: camera.CameraStatusActive}}},
		LiveStreamSessions: liveStreamSessionRepoSpy{
			deleteFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.DeleteResult, error) {
				if sessionID == 99 {
					return livestreamsessionentity.DeleteResult{}, nil
				}
				return livestreamsessionentity.DeleteResult{
					Deleted: true,
					Session: livestreamsessionentity.LiveStreamSession{ID: sessionID, DvrID: 1, CameraID: 10},
				}, nil
			},
		},
		Engine:        liveEngineSpy{},
		GlobalTimeout: time.Second,
	}

	out, err := u.BatchStopStreamSessions(context.Background(), requestcontext.RequestContext{}, []uint64{55, 99})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if out[55].Status != "ok" || out[55].Output.Session.ID != 55 {
		t.Fatalf("unexpected success item: %+v", out[55])
	}
	if out[99].Status != "error" || out[99].Message != "not_found" {
		t.Fatalf("unexpected error item: %+v", out[99])
	}
}
