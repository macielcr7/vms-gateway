package vmsops

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
)

func TestHeartbeatStreamSession_UnavailableWithoutRepository(t *testing.T) {
	_, err := (Usecase{}).HeartbeatStreamSession(context.Background(), requestcontext.RequestContext{}, 1, nil)
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestHeartbeatStreamSession_RenewsWithConfiguredTTL(t *testing.T) {
	streamID := "stream-10"
	u := Usecase{
		LiveStreamSessions: liveStreamSessionRepoSpy{
			renewFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64, gotStreamID *string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error) {
				if sessionID != 55 {
					t.Fatalf("sessionID=%d want 55", sessionID)
				}
				if gotStreamID == nil || *gotStreamID != streamID {
					t.Fatalf("streamID=%v want %q", gotStreamID, streamID)
				}
				if ttlSeconds != 90 {
					t.Fatalf("ttl=%d want 90", ttlSeconds)
				}
				return livestreamsessionentity.LiveStreamSession{ID: sessionID, StreamID: *gotStreamID}, nil
			},
		},
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	session, err := u.HeartbeatStreamSession(context.Background(), requestcontext.RequestContext{}, 55, &streamID)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if session.ID != 55 || session.StreamID != streamID {
		t.Fatalf("session=%+v", session)
	}
}
