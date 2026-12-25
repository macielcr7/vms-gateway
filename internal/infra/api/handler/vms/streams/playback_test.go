package streams

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	vp "github.com/macielcr7/vms-gateway/internal/application/service/system/videoperformance"
	vmsops "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	"github.com/macielcr7/vms-gateway/internal/config"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	session "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	live "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
	authsession "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	liverepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_stream_session"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type playbackAuth struct {
	authsession.Repository
	allow bool
}

func (playbackAuth) VerifyAccessToken(string, time.Time) (session.Session, error) {
	return session.Session{SessionID: 10, UserID: 11, RoleID: 4, CondominiumID: 100, IsActive: true, ExpiresAt: time.Now().Add(time.Minute)}, nil
}

func (a playbackAuth) GetSession(context.Context, requestcontext.RequestContext, uint64) (session.Session, error) {
	return a.VerifyAccessToken("", time.Time{})
}

func (a playbackAuth) HasPermission(_ context.Context, _ requestcontext.RequestContext, _ uint64, p string, _ time.Time) (bool, error) {
	return p == "live.manage" && a.allow, nil
}

type playbackRepository struct {
	liverepo.Repository
	scope uint64
	items []live.LiveStreamSession
}

func (p *playbackRepository) ListLiveStreamSessions(_ context.Context, actor requestcontext.RequestContext, _ pagination.Pagination, _ liverepo.ListFilter) ([]live.LiveStreamSession, pagination.Meta, error) {
	p.scope = actor.CondominiumID
	return p.items, pagination.Meta{Page: 1, PerPage: 20, Total: uint64(len(p.items))}, nil
}

func TestCameraPlaybackOnlyForAuthorizedActivePage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC().Truncate(time.Second)
	var reading vp.PlaybackReading
	reading.AddCamera(2, 17, vp.CameraReading{HasProducer: true, Connections: 2})
	reading.AddCamera(5, 17, vp.CameraReading{HasProducer: true, Connections: 99})
	snapshot := reading.Snapshot(now, vp.Playback{})
	for _, tc := range []struct {
		name                   string
		allow, active, monitor bool
	}{
		{"denied", false, true, true},
		{"authorized", true, true, true},
		{"history", true, false, true},
		{"no single source", true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			auth := playbackAuth{allow: tc.allow}
			repo := &playbackRepository{items: []live.LiveStreamSession{
				{ID: 1, DvrID: 2, CameraID: 17, CreatedAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Minute), StreamID: "camera-2-17"},
				{ID: 2, DvrID: 2, CameraID: 17, CreatedAt: now.Add(-time.Second), ExpiresAt: now.Add(time.Minute)},
			}}
			calls := 0
			deps := shared.Dependencies{TokenVerifier: auth, AuthSessions: auth, RBAC: auth, VmsUC: vmsops.Usecase{LiveStreamSessions: repo}}
			if tc.monitor {
				deps.VideoPlayback = func() vp.Playback {
					calls++
					if repo.scope != 100 {
						t.Fatal("read before the scoped list")
					}
					return snapshot
				}
			}
			handler := New(shared.NewContext(config.Config{EngineLiveOutputMode: "mjpeg"}, deps))
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/v1/vms/streams", nil)
			c.Request.Header.Set("Authorization", "Bearer test-token")
			handler.GetV1VmsStreams(c, openapi.GetV1VmsStreamsParams{OnlyActive: &tc.active})
			if !tc.allow {
				if rec.Code != http.StatusForbidden || calls != 0 || repo.scope != 0 {
					t.Fatal(rec.Code, calls, repo.scope)
				}
				return
			}
			var body openapi.LiveStreamSessionListResponse
			if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "private, no-store" ||
				json.Unmarshal(rec.Body.Bytes(), &body) != nil || len(body.Items) != 2 || repo.scope != 100 {
				t.Fatal(rec.Code, len(body.Items), repo.scope)
			}
			for _, item := range body.Items {
				p := item.Playback
				switch {
				case !tc.active:
					if p != nil || calls != 0 {
						t.Fatal("history read diagnostics")
					}
				case !tc.monitor:
					if p == nil || p.Status != openapi.LiveCameraPlaybackStatusUnavailable || p.Connections != nil {
						t.Fatal(p)
					}
				default:
					if calls != 1 || p == nil || p.Status != openapi.LiveCameraPlaybackStatusReady || p.Connections == nil || *p.Connections != 2 ||
						p.ObservedAt == nil || !p.ObservedAt.Equal(now) || p.WithoutViewersSince != nil {
						t.Fatalf("unexpected scoped result %+v, reads=%d", p, calls)
					}
				}
			}
		})
	}
}

func TestCameraPlaybackNoFalseIdleOrUnrelatedSources(t *testing.T) {
	now := time.Now().UTC()
	var reading vp.PlaybackReading
	reading.AddCamera(2, 17, vp.CameraReading{HasProducer: true})
	reading.AddCamera(2, 18, vp.CameraReading{HasProducer: true, Partial: true, Connections: 1})
	reading.AddCamera(2, 19, vp.CameraReading{HasProducer: true, Partial: true})
	snapshot := reading.Snapshot(now, reading.Snapshot(now.Add(-10*time.Second), vp.Playback{}))
	s := live.LiveStreamSession{ID: 1, DvrID: 2, CameraID: 17, CreatedAt: now.Add(-time.Second), ExpiresAt: now.Add(time.Minute)}
	got := mapCameraPlayback(snapshot, s)
	if got.Status != openapi.LiveCameraPlaybackStatusReady || got.WithoutViewersSince == nil || !got.WithoutViewersSince.Equal(s.CreatedAt) ||
		got.Connections == nil || *got.Connections != 0 {
		t.Fatal(got)
	}
	s.CameraID = 18
	got = mapCameraPlayback(snapshot, s)
	if got.Status != openapi.LiveCameraPlaybackStatusPartial || got.Connections == nil || *got.Connections != 1 || got.WithoutViewersSince != nil {
		t.Fatal(got)
	}
	s.CameraID = 17
	for _, change := range []func(*live.LiveStreamSession){
		func(s *live.LiveStreamSession) { s.StreamID = "camera-2-18" },
		func(s *live.LiveStreamSession) { s.CameraID = 19 },
		func(s *live.LiveStreamSession) { s.DvrID = 7 },
		func(s *live.LiveStreamSession) { s.CreatedAt = now.Add(time.Second) },
		func(s *live.LiveStreamSession) { s.StreamSwitchedAt = now.Add(time.Second) },
		func(s *live.LiveStreamSession) { s.ExpiresAt = now },
	} {
		invalid := s
		change(&invalid)
		got = mapCameraPlayback(snapshot, invalid)
		if got.Status != openapi.LiveCameraPlaybackStatusUnavailable || got.WithoutViewersSince != nil || got.ObservedAt != nil || got.Connections != nil {
			t.Fatal(got)
		}
	}
}
