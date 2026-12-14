package router

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	routingservice "github.com/macielcr7/vms-gateway/internal/application/service/routing"
	"github.com/macielcr7/vms-gateway/internal/config"
	apishared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/liveplayer"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	sharedmetrics "github.com/macielcr7/vms-gateway/internal/infra/service/shared/metrics"
)

type denyLimiter struct{}

func (denyLimiter) Allow(string, time.Time) bool { return false }

type trackingLimiter struct {
	keys  []string
	allow bool
}

func (l *trackingLimiter) Allow(key string, _ time.Time) bool {
	l.keys = append(l.keys, key)
	return l.allow
}

func TestTCPCheck_MissingPort(t *testing.T) {
	out := map[string]string{}
	ok := tcpCheck("db", "127.0.0.1", 10*time.Millisecond, out)
	if ok {
		t.Fatalf("expected not ok")
	}
	if out["db"] != "missing port" {
		t.Fatalf("details=%v", out)
	}
}

func TestTCPCheck_Ok(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	out := map[string]string{}
	ok := tcpCheck("db", ln.Addr().String(), 100*time.Millisecond, out)
	if !ok {
		t.Fatalf("expected ok, details=%v", out)
	}
	if _, exists := out["db"]; exists {
		t.Fatalf("expected no error detail")
	}
}

func TestDepsReady_CheckEngineFalse(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	ok, details := depsReady(context.Background(), nil, ln.Addr().String(), "127.0.0.1:0", "single", false, nil, false, nil)
	if !ok {
		t.Fatalf("expected ok, details=%v", details)
	}
	if _, exists := details["vms-engine"]; !exists {
		t.Fatalf("expected optional engine degradation, got %v", details)
	}
}

func TestDepsReady_KubernetesDirectory(t *testing.T) {
	ok, details := depsReady(
		context.Background(),
		nil,
		"127.0.0.1:1",
		"",
		"kubernetes",
		true,
		fakeDirectory{targets: []routingservice.EngineTarget{{EngineID: "engine-0", Addr: "engine-0:50052"}}},
		false,
		nil,
	)
	if ok {
		t.Fatalf("expected database check to fail")
	}
	if _, exists := details["vms-database"]; !exists {
		t.Fatalf("expected database detail, got %v", details)
	}
}

func TestDepsReadyRequiresFunctionalDatabaseResponse(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ok, details := depsReady(context.Background(), func(ctx context.Context) error {
		deadline, bounded := ctx.Deadline()
		if !bounded || time.Until(deadline) > time.Second {
			t.Fatalf("probe should use a short RPC deadline: %v", deadline)
		}
		return context.DeadlineExceeded
	}, ln.Addr().String(), "", "single", false, nil, false, nil)
	if ok || details["vms-database"] == "" {
		t.Fatalf("functional failure did not block readiness: %v", details)
	}
}

func TestEngineDiscoveryCheck_NoTargets(t *testing.T) {
	out := map[string]string{}
	ok := engineDiscoveryCheck(context.Background(), fakeDirectory{}, out, nil)
	if ok {
		t.Fatalf("expected not ok")
	}
	if out["vms-engine"] != "no ready engine targets" {
		t.Fatalf("details=%v", out)
	}
}

func TestEngineDiscoveryCheck_Error(t *testing.T) {
	out := map[string]string{}
	ok := engineDiscoveryCheck(context.Background(), fakeDirectory{err: errors.New("boom")}, out, nil)
	if ok {
		t.Fatalf("expected not ok")
	}
	if out["vms-engine"] != "boom" {
		t.Fatalf("details=%v", out)
	}
}

func TestJSONEncode_DoesNotEscapeHTML(t *testing.T) {
	rr := httptest.NewRecorder()
	_ = jsonEncode(rr, map[string]string{"x": "<tag>"})
	got := rr.Body.String()
	if !strings.Contains(got, "<tag>") {
		t.Fatalf("expected raw html in json, got %q", got)
	}
	if strings.Contains(got, "\\u003c") {
		t.Fatalf("expected html not escaped, got %q", got)
	}
}

func TestRegisterOperationalRoutes_InternalMetricsUsesSharedSecret(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cfg := config.Config{EngineCallbackSecret: "metrics-secret"}
	collector := sharedmetrics.NewCollector()
	collector.Observe("metrics.seed", http.MethodGet, http.StatusOK, 25*time.Millisecond)

	deps := apishared.Dependencies{Collector: collector}
	mw := middleware.New(cfg, nil, nil, nil, collector, nil, nil, nil)

	r := gin.New()
	registerOperationalRoutes(r, mw, cfg, deps)

	req := httptest.NewRequest(http.MethodGet, "/internal/v1/system/metrics", nil)
	req.Header.Set("Authorization", "Bearer metrics-secret")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	if !strings.Contains(body, "vms_gateway_http_requests_total") {
		t.Fatalf("expected gateway metrics output, got %q", body)
	}
	if !strings.Contains(body, "route=\"metrics.seed\"") {
		t.Fatalf("expected seeded metric label, got %q", body)
	}
}

func TestRegisterOperationalRoutes_EngineStorageIsInternalOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := config.Config{EngineCallbackSecret: "storage-secret"}
	mw := middleware.New(cfg, nil, nil, nil, nil, nil, nil, nil)
	r := gin.New()
	registerOperationalRoutes(r, mw, cfg, apishared.Dependencies{})
	body := `{"dvr_id":3,"observed_at_ms":` + strconv.FormatInt(time.Now().UTC().UnixMilli(), 10) + `,"state":"healthy","disk_count":1,"failed_disks":0,"channels":[]}`

	for _, tc := range []struct {
		name   string
		path   string
		secret string
		status int
	}{
		{name: "missing secret", path: "/internal/v1/engine/storage", status: http.StatusUnauthorized},
		{name: "valid secret reaches storage use case", path: "/internal/v1/engine/storage", secret: "storage-secret", status: http.StatusServiceUnavailable},
		{name: "no public alias", path: "/v1/system/storage", secret: "storage-secret", status: http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			if tc.secret != "" {
				req.Header.Set("X-Engine-Callback-Secret", tc.secret)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatalf("status=%d want=%d body=%s", w.Code, tc.status, w.Body.String())
			}
		})
	}
}

func TestRegisterOperationalRoutes_HealthAndReadyBypassPublicRateLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	cfg := config.Config{
		DatabaseGRPCAddr: ln.Addr().String(),
		CheckEngineReady: false,
	}
	mw := middleware.New(cfg, nil, nil, nil, nil, denyLimiter{}, nil, nil)

	r := gin.New()
	registerOperationalRoutes(r, mw, cfg, apishared.Dependencies{})

	for _, tc := range []struct {
		name string
		path string
	}{
		{name: "healthz", path: "/healthz"},
		{name: "readyz", path: "/readyz"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://example.test"+tc.path, nil)
			rr := httptest.NewRecorder()
			r.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
			}
		})
	}
}

func TestBrowserCORSMiddleware_AllowsConfiguredPreflight(t *testing.T) {
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.Use(browserCORSMiddleware(config.Config{
		CORSAllowedOrigins: []string{"https://client.example.test"},
	}))
	r.Use(func(c *gin.Context) {
		t.Fatalf("handler chain should stop on preflight")
	})

	req := httptest.NewRequest(http.MethodOptions, "http://api.example.test/v1/auth/login", nil)
	req.Header.Set("Origin", "https://client.example.test")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if got := rr.Header().Get("Access-Control-Allow-Origin"); got != "https://client.example.test" {
		t.Fatalf("Access-Control-Allow-Origin=%q", got)
	}
	if got := rr.Header().Get("Access-Control-Allow-Methods"); got != corsAllowMethods {
		t.Fatalf("Access-Control-Allow-Methods=%q", got)
	}
	if got := rr.Header().Get("Access-Control-Allow-Headers"); got != corsAllowHeaders {
		t.Fatalf("Access-Control-Allow-Headers=%q", got)
	}
}

func TestRegisterGo2RTCProxyRoute_RewritesPrefixAndUsesDedicatedMediaRateLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		secret    = "player-secret"
		sessionID = uint64(55)
		streamID  = "camera-1"
	)
	expiresUnix := time.Now().UTC().Add(time.Minute).Unix()
	accessToken := liveplayer.BuildGo2RTCAccessToken(secret, sessionID, streamID, expiresUnix)

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/stream.html" {
			t.Fatalf("path=%q", r.URL.Path)
		}
		if got := r.URL.Query().Get("src"); got != "camera-1" {
			t.Fatalf("src=%q", got)
		}
		if got := r.URL.Query().Get("mode"); got != "rtc" {
			t.Fatalf("mode=%q", got)
		}
		if got := r.URL.Query().Get("vms_session_id"); got != "" {
			t.Fatalf("expected sanitized query, got vms_session_id=%q", got)
		}
		if got := r.Header.Get("X-Forwarded-Host"); got != "api.example.test" {
			t.Fatalf("X-Forwarded-Host=%q", got)
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'")
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("proxied"))
	}))
	defer target.Close()

	cfg := config.Config{
		Go2rtcProxyTargetURL:      target.URL,
		LiveStreamPlayerURLSecret: secret,
		LivePlayerFrameAncestors:  []string{"'self'", "https://client.example.test"},
		TrustedProxyCIDRs:         []string{"10.0.0.0/8"},
	}
	mediaLimiter := &trackingLimiter{allow: true}
	mw := middleware.New(cfg, nil, nil, nil, nil, denyLimiter{}, nil, mediaLimiter)

	r := gin.New()
	if err := registerGo2RTCProxyRoute(r, mw, cfg, apishared.Dependencies{}); err != nil {
		t.Fatalf("registerGo2RTCProxyRoute() err=%v", err)
	}

	req := httptest.NewRequest(
		http.MethodGet,
		"http://api.example.test/go2rtc/stream.html?src=camera-1&mode=rtc&vms_session_id=55&vms_expires="+
			strconv.FormatInt(expiresUnix, 10)+"&vms_access_token="+accessToken,
		nil,
	)
	req.RemoteAddr = "10.1.2.3:4567"
	req.Header.Set("X-Forwarded-For", "203.0.113.30")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if body := rr.Body.String(); body != "proxied" {
		t.Fatalf("body=%q", body)
	}
	if got := rr.Header().Get("X-Frame-Options"); got != "" {
		t.Fatalf("expected X-Frame-Options removed, got %q", got)
	}
	if got := rr.Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Fatalf("Referrer-Policy=%q", got)
	}
	csp := rr.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "frame-ancestors 'self' https://client.example.test") {
		t.Fatalf("Content-Security-Policy=%q", csp)
	}
	if got, want := len(mediaLimiter.keys), 1; got != want {
		t.Fatalf("media limiter keys=%v", mediaLimiter.keys)
	}
	if got, want := mediaLimiter.keys[0], "route:gateway.go2rtc.proxy|session:55|ip:203.0.113.30"; got != want {
		t.Fatalf("media limiter key=%q want=%q", got, want)
	}
}

func TestRegisterGo2RTCProxyRoute_RejectsUnsignedEntryRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cfg := config.Config{
		Go2rtcProxyTargetURL:      "http://example.invalid",
		LiveStreamPlayerURLSecret: "player-secret",
	}
	mw := middleware.New(cfg, nil, nil, nil, nil, nil, nil, nil)

	r := gin.New()
	if err := registerGo2RTCProxyRoute(r, mw, cfg, apishared.Dependencies{}); err != nil {
		t.Fatalf("registerGo2RTCProxyRoute() err=%v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "http://api.example.test/go2rtc/stream.html?src=camera-1", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestRegisterGo2RTCProxyRoute_AllowsSubrequestWithSignedReferer(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		secret    = "player-secret"
		sessionID = uint64(55)
		streamID  = "camera-1"
	)
	expiresUnix := time.Now().UTC().Add(time.Minute).Unix()
	accessToken := liveplayer.BuildGo2RTCAccessToken(secret, sessionID, streamID, expiresUnix)

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/webrtc" {
			t.Fatalf("path=%q", r.URL.Path)
		}
		if got := r.URL.Query().Get("src"); got != "camera-1" {
			t.Fatalf("src=%q", got)
		}
		if got := r.URL.Query().Get("vms_access_token"); got != "" {
			t.Fatalf("expected sanitized query, got vms_access_token=%q", got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("subrequest-ok"))
	}))
	defer target.Close()

	cfg := config.Config{
		Go2rtcProxyTargetURL:      target.URL,
		LiveStreamPlayerURLSecret: secret,
	}
	mw := middleware.New(cfg, nil, nil, nil, nil, nil, nil, nil)

	r := gin.New()
	if err := registerGo2RTCProxyRoute(r, mw, cfg, apishared.Dependencies{}); err != nil {
		t.Fatalf("registerGo2RTCProxyRoute() err=%v", err)
	}

	referer := "http://api.example.test/go2rtc/stream.html?src=camera-1&mode=rtc&vms_session_id=55&vms_expires=" +
		strconv.FormatInt(expiresUnix, 10) + "&vms_access_token=" + accessToken
	req := httptest.NewRequest(http.MethodGet, "http://api.example.test/go2rtc/api/webrtc?src=camera-1", nil)
	req.Header.Set("Referer", referer)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if body := rr.Body.String(); body != "subrequest-ok" {
		t.Fatalf("body=%q", body)
	}
}

func TestRegisterGo2RTCProxyRoute_AllowsStaticAssetWithoutSignedAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/video-rtc.js" {
			t.Fatalf("path=%q", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("asset-ok"))
	}))
	defer target.Close()

	cfg := config.Config{
		Go2rtcProxyTargetURL:      target.URL,
		LiveStreamPlayerURLSecret: "player-secret",
	}
	mw := middleware.New(cfg, nil, nil, nil, nil, nil, nil, nil)

	r := gin.New()
	if err := registerGo2RTCProxyRoute(r, mw, cfg, apishared.Dependencies{}); err != nil {
		t.Fatalf("registerGo2RTCProxyRoute() err=%v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "http://api.example.test/go2rtc/video-rtc.js", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if body := rr.Body.String(); body != "asset-ok" {
		t.Fatalf("body=%q", body)
	}
}

func TestRegisterGo2RTCProxyRoute_RewritesStreamHTMLToPropagateAccessQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		secret    = "player-secret"
		sessionID = uint64(55)
		streamID  = "camera-1"
	)
	expiresUnix := time.Now().UTC().Add(time.Minute).Unix()
	accessToken := liveplayer.BuildGo2RTCAccessToken(secret, sessionID, streamID, expiresUnix)

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html>
<script type="module">
    const params = new URLSearchParams(location.search);
    const video = document.createElement('video-stream');
        video.src = new URL('api/ws?src=' + encodeURIComponent(streams[i]), location.href);
</script>`))
	}))
	defer target.Close()

	cfg := config.Config{
		Go2rtcProxyTargetURL:      target.URL,
		LiveStreamPlayerURLSecret: secret,
	}
	mw := middleware.New(cfg, nil, nil, nil, nil, nil, nil, nil)

	r := gin.New()
	if err := registerGo2RTCProxyRoute(r, mw, cfg, apishared.Dependencies{}); err != nil {
		t.Fatalf("registerGo2RTCProxyRoute() err=%v", err)
	}

	req := httptest.NewRequest(
		http.MethodGet,
		"http://api.example.test/go2rtc/stream.html?src=camera-1&vms_session_id=55&vms_expires="+
			strconv.FormatInt(expiresUnix, 10)+"&vms_access_token="+accessToken,
		nil,
	)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	if !strings.Contains(body, "const wsURL = new URL('api/ws?src=' + encodeURIComponent(streams[i]), location.href);") {
		t.Fatalf("expected ws url rewrite, got %q", body)
	}
	if !strings.Contains(body, "wsURL.searchParams.set(key, value);") {
		t.Fatalf("expected access query propagation, got %q", body)
	}
}

func TestOpenAPIRequestValidator_RejectsInvalidLoginBody(t *testing.T) {
	gin.SetMode(gin.TestMode)

	validator, err := newOpenAPIRequestValidator()
	if err != nil {
		t.Fatalf("newOpenAPIRequestValidator() err=%v", err)
	}

	r := gin.New()
	r.Use(validator)
	r.POST("/v1/auth/login", func(c *gin.Context) {
		t.Fatalf("handler should not run")
	})

	req := httptest.NewRequest(http.MethodPost, "http://example.test/v1/auth/login", strings.NewReader(`{"username":"admin"}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `"code":"bad_request"`) {
		t.Fatalf("expected bad_request code, got %s", rr.Body.String())
	}
}

func TestOpenAPIRequestValidator_RestoresBodyForHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)

	validator, err := newOpenAPIRequestValidator()
	if err != nil {
		t.Fatalf("newOpenAPIRequestValidator() err=%v", err)
	}

	r := gin.New()
	r.Use(validator)
	r.POST("/v1/auth/login", func(c *gin.Context) {
		body, readErr := io.ReadAll(c.Request.Body)
		if readErr != nil {
			t.Fatalf("ReadAll() err=%v", readErr)
		}
		if !strings.Contains(string(body), `"password":"secret"`) {
			t.Fatalf("body=%s", string(body))
		}
		c.Status(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "http://example.test/v1/auth/login", strings.NewReader(`{"username":"admin","password":"secret"}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestOpenAPIRequestValidator_InvalidPathParamReturnsNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)

	validator, err := newOpenAPIRequestValidator()
	if err != nil {
		t.Fatalf("newOpenAPIRequestValidator() err=%v", err)
	}

	r := gin.New()
	r.Use(validator)
	r.GET("/v1/database/dvrs/:id", func(c *gin.Context) {
		t.Fatalf("handler should not run")
	})

	req := httptest.NewRequest(http.MethodGet, "http://example.test/v1/database/dvrs/not-a-number", nil)
	rr := httptest.NewRecorder()

	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `"code":"not_found"`) {
		t.Fatalf("expected not_found code, got %s", rr.Body.String())
	}
}

func TestOpenAPIRequestValidator_SkipsOperationalRoutesOutsideSpec(t *testing.T) {
	gin.SetMode(gin.TestMode)

	validator, err := newOpenAPIRequestValidator()
	if err != nil {
		t.Fatalf("newOpenAPIRequestValidator() err=%v", err)
	}

	r := gin.New()
	r.Use(validator)
	r.GET("/healthz", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "http://example.test/healthz", nil)
	rr := httptest.NewRecorder()

	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
}

type fakeDirectory struct {
	targets []routingservice.EngineTarget
	err     error
}

func (f fakeDirectory) ListReady(context.Context) ([]routingservice.EngineTarget, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.targets, nil
}
