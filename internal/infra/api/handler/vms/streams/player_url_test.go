package streams

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/config"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
	handlershared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/liveplayer"
)

func TestHandler_buildSignedPlayerWSURL_ReturnsSignedWebSocketURL(t *testing.T) {
	ginCtx := handlershared.NewContext(config.Config{
		LiveStreamPlayerURLSecret:     "player-secret",
		LiveStreamPlayerURLTTLSeconds: 300,
	}, handlershared.Dependencies{})
	h := New(ginCtx)

	session := livestreamsessionentity.LiveStreamSession{
		ID:        55,
		DvrID:     7,
		CameraID:  11,
		StreamID:  "camera-7-11",
		ExpiresAt: time.Now().UTC().Add(2 * time.Minute),
	}
	req := httptest.NewRequest(http.MethodGet, "https://api.example.test/v1/vms/streams/55", nil)

	raw := h.buildSignedPlayerWSURL(req, session)
	if raw == "" {
		t.Fatalf("expected signed ws url")
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("Parse() err=%v", err)
	}
	if got, want := parsed.Scheme, "wss"; got != want {
		t.Fatalf("scheme=%q want=%q", got, want)
	}
	if got, want := parsed.Host, "api.example.test"; got != want {
		t.Fatalf("host=%q want=%q", got, want)
	}
	if got, want := parsed.Path, "/go2rtc/api/ws"; got != want {
		t.Fatalf("path=%q want=%q", got, want)
	}
	if got, want := parsed.Query().Get("src"), "camera-7-11"; got != want {
		t.Fatalf("src=%q want=%q", got, want)
	}
	if got, want := parsed.Query().Get("vms_session_id"), "55"; got != want {
		t.Fatalf("vms_session_id=%q want=%q", got, want)
	}

	expiresUnix, err := strconv.ParseInt(parsed.Query().Get("vms_expires"), 10, 64)
	if err != nil {
		t.Fatalf("ParseInt() err=%v", err)
	}
	if !liveplayer.VerifyGo2RTCAccessToken(
		"player-secret",
		session.ID,
		session.StreamID,
		expiresUnix,
		parsed.Query().Get("vms_access_token"),
	) {
		t.Fatalf("expected signed access token to validate")
	}
}

func TestHandler_mapOpenAPILiveStreamSession_ExposesLegacyAndCustomPlayerURLs(t *testing.T) {
	ginCtx := handlershared.NewContext(config.Config{
		LiveStreamPlayerURLSecret:     "player-secret",
		LiveStreamPlayerURLTTLSeconds: 300,
	}, handlershared.Dependencies{})
	h := New(ginCtx)

	session := livestreamsessionentity.LiveStreamSession{
		ID:        55,
		DvrID:     7,
		CameraID:  11,
		UserID:    3,
		StreamID:  "camera-7-11",
		ExpiresAt: time.Now().UTC().Add(2 * time.Minute),
	}
	req := httptest.NewRequest(http.MethodGet, "https://api.example.test/v1/vms/streams/55", nil)

	session.CreatedAt = time.Now().UTC().Add(-time.Minute)
	out := h.mapOpenAPILiveStreamSession(req, session)
	if out.CreatedAt == nil || !out.CreatedAt.Equal(session.CreatedAt) {
		t.Fatalf("unexpected live start: %v", out.CreatedAt)
	}
	if out.PlayerKind == nil || *out.PlayerKind != "go2rtc" {
		t.Fatalf("expected go2rtc player_kind, got %v", out.PlayerKind)
	}
	if out.PlayerUrl == nil || *out.PlayerUrl == "" {
		t.Fatalf("expected legacy player_url")
	}
	if out.WsUrl == nil || *out.WsUrl == "" {
		t.Fatalf("expected ws_url")
	}
	if out.RtspUrl == nil || *out.RtspUrl != "rtsp://api.example.test:8554/camera-7-11" {
		t.Fatalf("expected rtsp_url, got %v", out.RtspUrl)
	}
}

func TestHandler_mapOpenAPILiveStreamSession_ExposesMjpegPlayerWhenGatewayOutputModeIsMjpeg(t *testing.T) {
	ginCtx := handlershared.NewContext(config.Config{
		EngineLiveOutputMode:          "mjpeg",
		LiveStreamPlayerURLSecret:     "player-secret",
		LiveStreamPlayerURLTTLSeconds: 300,
	}, handlershared.Dependencies{})
	h := New(ginCtx)

	session := livestreamsessionentity.LiveStreamSession{
		ID:        55,
		DvrID:     7,
		CameraID:  11,
		StreamID:  "camera-7-11",
		ExpiresAt: time.Now().UTC().Add(2 * time.Minute),
	}
	req := httptest.NewRequest(http.MethodGet, "https://api.example.test/v1/vms/streams/55", nil)

	out := h.mapOpenAPILiveStreamSession(req, session)
	if out.PlayerKind == nil || *out.PlayerKind != "mjpeg" {
		t.Fatalf("expected mjpeg player_kind, got %v", out.PlayerKind)
	}
	if out.WsUrl != nil {
		t.Fatalf("expected ws_url to be omitted in mjpeg mode, got %v", out.WsUrl)
	}
	if out.PlayerUrl == nil || *out.PlayerUrl == "" {
		t.Fatalf("expected player_url for mjpeg mode")
	}

	parsed, err := url.Parse(*out.PlayerUrl)
	if err != nil {
		t.Fatalf("Parse() err=%v", err)
	}
	if got, want := parsed.Query().Get("mode"), "mjpeg"; got != want {
		t.Fatalf("mode=%q want=%q", got, want)
	}
}

func TestHandler_go2RTCBaseURL_ReplacesLoopbackPublicHostWithRequestHost(t *testing.T) {
	ginCtx := handlershared.NewContext(config.Config{
		Go2rtcPublicBaseURL:           "http://localhost:8080/go2rtc",
		LiveStreamPlayerURLSecret:     "player-secret",
		LiveStreamPlayerURLTTLSeconds: 300,
	}, handlershared.Dependencies{})
	h := New(ginCtx)

	req := httptest.NewRequest(http.MethodGet, "http://10.0.2.2:8080/v1/vms/streams/55", nil)

	if got, want := h.go2RTCBaseURL(req), "http://10.0.2.2:8080/go2rtc"; got != want {
		t.Fatalf("go2RTCBaseURL()=%q want=%q", got, want)
	}
}
