package router

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	vmsops "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	"github.com/macielcr7/vms-gateway/internal/config"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	sessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	replayentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
	authrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/session"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
	replayrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
	apihandler "github.com/macielcr7/vms-gateway/internal/infra/api/handler"
	apishared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
)

type playbackTokenVerifier struct{}

func (playbackTokenVerifier) VerifyAccessToken(string, time.Time) (sessionentity.Session, error) {
	return sessionentity.Session{SessionID: 1, UserID: 2}, nil
}

type playbackAuthSessions struct{ authrepo.Repository }

func (playbackAuthSessions) GetSession(context.Context, requestcontext.RequestContext, uint64) (sessionentity.Session, error) {
	return sessionentity.Session{SessionID: 1, UserID: 2, RoleID: 1, IsActive: true}, nil
}

type playbackRBAC struct{ allow bool }

func (r playbackRBAC) HasPermission(_ context.Context, _ requestcontext.RequestContext, _ uint64, permission string, _ time.Time) (bool, error) {
	return r.allow && (permission == "recordings.read" || permission == "replays.read"), nil
}

type playbackRecordings struct{ recordingrepo.Repository }

func (playbackRecordings) GetRecording(_ context.Context, rctx requestcontext.RequestContext, id uint64) (recordingentity.Recording, error) {
	if rctx.UserID != 2 || id != 7 {
		return recordingentity.Recording{}, interfaces.ErrNotFound
	}
	return recordingentity.Recording{ID: id, Mp4FilePath: "recordings/7.mp4"}, nil
}

type playbackReplays struct{ replayrepo.Repository }

func (playbackReplays) GetReplaySession(_ context.Context, rctx requestcontext.RequestContext, id uint64) (replayentity.ReplaySession, error) {
	if rctx.UserID != 2 || id != 8 {
		return replayentity.ReplaySession{}, interfaces.ErrNotFound
	}
	return replayentity.ReplaySession{ID: id, Mp4FilePath: "replays/8.mp4"}, nil
}

type routerPlaybackStore struct {
	heads []string
	opens int
}

func (s *routerPlaybackStore) Head(_ context.Context, relativePath string) (interfaces.MediaObjectInfo, error) {
	s.heads = append(s.heads, relativePath)
	return interfaces.MediaObjectInfo{Size: 10, ETag: `"v1"`}, nil
}
func (s *routerPlaybackStore) Open(_ context.Context, _ string, offset, end int64, _ string) (io.ReadCloser, error) {
	s.opens++
	return io.NopCloser(bytes.NewReader([]byte("abcdefghij")[offset : end+1])), nil
}

func TestPlaybackRoutesAuthorizeHeadAndStreamRanges(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &routerPlaybackStore{}
	cfg := config.Config{MediaStorageDriver: "local", MediaPlaybackStorageDriver: "s3"}
	deps := apishared.Dependencies{
		TokenVerifier: playbackTokenVerifier{}, AuthSessions: playbackAuthSessions{}, RBAC: playbackRBAC{allow: true},
		VmsUC: vmsops.Usecase{Recordings: playbackRecordings{}, ReplaySessions: playbackReplays{}}, MediaPlaybackStore: store,
	}
	router := NewEngine(cfg, deps, apihandler.New(cfg, deps))
	for _, tc := range []struct{ path, key string }{
		{"/v1/vms/recordings/7/playback", "recordings/7.mp4"},
		{"/v1/vms/replays/8/playback", "replays/8.mp4"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			before := len(store.heads)
			unauthorized := httptest.NewRecorder()
			router.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodHead, tc.path, nil))
			if unauthorized.Code != http.StatusUnauthorized || len(store.heads) != before {
				t.Fatalf("unauthorized status=%d head calls=%v", unauthorized.Code, store.heads)
			}

			head := httptest.NewRequest(http.MethodHead, tc.path, nil)
			head.Header.Set("Authorization", "Bearer token")
			headResponse := httptest.NewRecorder()
			router.ServeHTTP(headResponse, head)
			if headResponse.Code != 200 || headResponse.Body.Len() != 0 || headResponse.Header().Get("Content-Length") != "10" ||
				len(store.heads) != before+1 || store.heads[before] != tc.key || store.opens != 0 {
				t.Fatalf("HEAD status=%d body=%q headers=%v store=%+v", headResponse.Code, headResponse.Body.String(), headResponse.Header(), store)
			}

			get := httptest.NewRequest(http.MethodGet, tc.path, nil)
			get.Header.Set("Authorization", "Bearer token")
			get.Header.Set("Range", "bytes=2-5")
			getResponse := httptest.NewRecorder()
			router.ServeHTTP(getResponse, get)
			if getResponse.Code != 206 || getResponse.Body.String() != "cdef" || getResponse.Header().Get("Content-Range") != "bytes 2-5/10" {
				t.Fatalf("GET status=%d body=%q headers=%v", getResponse.Code, getResponse.Body.String(), getResponse.Header())
			}
			store.opens = 0
		})
	}

	deps.RBAC = playbackRBAC{allow: false}
	deniedRouter := NewEngine(cfg, deps, apihandler.New(cfg, deps))
	before := len(store.heads)
	denied := httptest.NewRequest(http.MethodHead, "/v1/vms/recordings/7/playback", nil)
	denied.Header.Set("Authorization", "Bearer token")
	deniedResponse := httptest.NewRecorder()
	deniedRouter.ServeHTTP(deniedResponse, denied)
	if deniedResponse.Code != http.StatusForbidden || len(store.heads) != before {
		t.Fatalf("denied status=%d head calls=%v", deniedResponse.Code, store.heads)
	}
}
