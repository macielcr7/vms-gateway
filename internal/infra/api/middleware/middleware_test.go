package middleware

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/config"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	sessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
)

type denyLimiter struct{}

func (denyLimiter) Allow(string, time.Time) bool { return false }

func TestMiddlewares_WrapPublic_SetsCorrelationAndRequestID(t *testing.T) {
	cfg := config.Config{}
	mw := New(cfg, nil, nil, nil, nil, nil, nil, nil)

	h := mw.WrapPublic(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if CorrelationID(r) == "" {
			t.Fatalf("expected correlation id")
		}
		if RequestID(r) == "" {
			t.Fatalf("expected request id")
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "http://example/healthz", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestMiddlewares_WrapPublic_UsesProvidedCorrelationAndRequestID(t *testing.T) {
	cfg := config.Config{}
	mw := New(cfg, nil, nil, nil, nil, nil, nil, nil)

	h := mw.WrapPublic(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := CorrelationID(r); got != "corr-123" {
			t.Fatalf("correlation_id=%q", got)
		}
		if got := RequestID(r); got != "req-456" {
			t.Fatalf("request_id=%q", got)
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "http://example/healthz", nil)
	req.Header.Set("X-Correlation-Id", " corr-123 ")
	req.Header.Set("X-Request-Id", " req-456 ")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestMiddlewares_WrapPublicNoRateLimit_BypassesLimiter(t *testing.T) {
	cfg := config.Config{}
	mw := New(cfg, nil, nil, nil, nil, denyLimiter{}, nil, nil)

	h := mw.WrapPublicNoRateLimit("healthz", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "http://example/healthz", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestMiddlewares_WrapPublicMedia_UsesDedicatedLimiter(t *testing.T) {
	cfg := config.Config{TrustedProxyCIDRs: []string{"10.0.0.0/8"}}
	lim := &trackingLimiter{allow: true}
	mw := New(cfg, nil, nil, nil, nil, denyLimiter{}, nil, lim)

	h := mw.WrapPublicMedia("gateway.streams.player", func(r *http.Request) string {
		return PublicMediaSessionRateLimitKey("gateway.streams.player", 55, ClientIP(r))
	}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "http://example/v1/vms/streams/55/player", nil)
	req.RemoteAddr = "10.2.3.4:1234"
	req.Header.Set("X-Forwarded-For", "203.0.113.20")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
	if got, want := len(lim.keys), 1; got != want {
		t.Fatalf("rate limit keys=%d want=%d", got, want)
	}
	if got, want := lim.keys[0], "route:gateway.streams.player|session:55|ip:203.0.113.20"; got != want {
		t.Fatalf("rate limit key=%q want=%q", got, want)
	}
}

func TestClientIPUsesPeerUnlessForwardedHeaderComesFromTrustedProxy(t *testing.T) {
	t.Run("untrusted peer cannot spoof forwarded address", func(t *testing.T) {
		mw := New(config.Config{TrustedProxyCIDRs: []string{"10.0.0.0/8"}}, nil, nil, nil, nil, nil, nil, nil)
		h := mw.WrapPublic(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got := ClientIP(r); got != "198.51.100.8" {
				t.Errorf("ClientIP()=%q want peer address", got)
			}
		}))
		req := httptest.NewRequest(http.MethodGet, "http://example/", nil)
		req.RemoteAddr = "198.51.100.8:4321"
		req.Header.Set("X-Forwarded-For", "203.0.113.9")
		h.ServeHTTP(httptest.NewRecorder(), req)
	})

	t.Run("trusted chain chooses nearest untrusted address and normalizes it", func(t *testing.T) {
		mw := New(config.Config{TrustedProxyCIDRs: []string{"10.0.0.0/8"}}, nil, nil, nil, nil, nil, nil, nil)
		h := mw.WrapPublic(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got := ClientIP(r); got != "198.51.100.10" {
				t.Errorf("ClientIP()=%q want nearest untrusted address", got)
			}
		}))
		req := httptest.NewRequest(http.MethodGet, "http://example/", nil)
		req.RemoteAddr = "10.1.2.3:4321"
		req.Header.Set("X-Forwarded-For", "203.0.113.9, 198.51.100.10")
		h.ServeHTTP(httptest.NewRecorder(), req)
	})

	t.Run("direct IPv6 peer is canonical", func(t *testing.T) {
		mw := New(config.Config{}, nil, nil, nil, nil, nil, nil, nil)
		h := mw.WrapPublic(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got := ClientIP(r); got != "2001:db8::1" {
				t.Errorf("ClientIP()=%q want canonical IPv6", got)
			}
		}))
		req := httptest.NewRequest(http.MethodGet, "http://example/", nil)
		req.RemoteAddr = "[2001:0db8:0:0::1]:4321"
		h.ServeHTTP(httptest.NewRecorder(), req)
	})
}

func TestMiddlewares_WrapInternal_ValidatesEngineCallbackSecret(t *testing.T) {
	cfg := config.Config{EngineCallbackSecret: "test-secret"}
	mw := New(cfg, nil, nil, nil, nil, nil, nil, nil)

	h := mw.WrapInternal("gateway.internal.engine.recordings.complete", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if CorrelationID(r) == "" {
			t.Fatalf("expected correlation id")
		}
		if RequestID(r) == "" {
			t.Fatalf("expected request id")
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	t.Run("authorized", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://example/internal/v1/engine/recordings/complete", nil)
		req.Header.Set("X-Engine-Callback-Secret", "test-secret")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusNoContent {
			t.Fatalf("status=%d", rr.Code)
		}
	})

	t.Run("unauthorized", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://example/internal/v1/engine/recordings/complete", nil)
		req.Header.Set("X-Engine-Callback-Secret", "wrong-secret")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("status=%d", rr.Code)
		}
	})

	t.Run("authorized with bearer token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://example/internal/v1/system/metrics", nil)
		req.Header.Set("Authorization", "Bearer test-secret")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusNoContent {
			t.Fatalf("status=%d", rr.Code)
		}
	})
}

type fakeTokenVerifier struct {
	verifyFn func(token string, now time.Time) (sessionentity.Session, error)
}

func (f fakeTokenVerifier) VerifyAccessToken(token string, now time.Time) (sessionentity.Session, error) {
	return f.verifyFn(token, now)
}

type fakeSessionRepo struct {
	getFn func(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (sessionentity.Session, error)
}

func (f fakeSessionRepo) CreateSession(ctx context.Context, rctx requestcontext.RequestContext, userID, authGeneration uint64, refreshTokenHash string, expiresAt time.Time, ipAddress, userAgent string) (uint64, error) {
	return 0, nil
}

func (f fakeSessionRepo) GetSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (sessionentity.Session, error) {
	return f.getFn(ctx, rctx, sessionID)
}

func (f fakeSessionRepo) GetSessionByRefreshTokenHash(ctx context.Context, rctx requestcontext.RequestContext, refreshTokenHash string) (sessionentity.Session, error) {
	return sessionentity.Session{}, nil
}

func (f fakeSessionRepo) RotateSessionRefreshToken(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64, refreshTokenHash string, expiresAt time.Time) error {
	return nil
}

func (f fakeSessionRepo) LogoutSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (bool, error) {
	return false, nil
}

func (f fakeSessionRepo) LogoutUserSessions(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (uint64, error) {
	return 0, nil
}

func TestMiddlewares_WrapAuth_RejectsInactiveSession(t *testing.T) {
	cfg := config.Config{}
	mw := New(cfg, fakeTokenVerifier{verifyFn: func(token string, now time.Time) (sessionentity.Session, error) {
		return sessionentity.Session{SessionID: 11, UserID: 22, RoleID: 33, ExpiresAt: now.Add(5 * time.Minute)}, nil
	}}, fakeSessionRepo{getFn: func(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (sessionentity.Session, error) {
		return sessionentity.Session{SessionID: sessionID, UserID: 22, RoleID: 33, IsActive: false, ExpiresAt: time.Now().UTC().Add(5 * time.Minute)}, nil
	}}, nil, nil, nil, nil, nil)

	h := mw.WrapAuth("auth.test", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "http://example/private", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestWrapAuth_CurrentPasswordPolicyOverridesBearerAndFallback(t *testing.T) {
	sess := sessionentity.Session{SessionID: 11, UserID: 22, RoleID: 1, IsActive: true, ExpiresAt: time.Now().Add(time.Hour)}
	mw := New(config.Config{}, fakeTokenVerifier{verifyFn: func(string, time.Time) (sessionentity.Session, error) {
		return sessionentity.Session{SessionID: 11, UserID: 22, RoleID: 1}, nil
	}}, fakeSessionRepo{getFn: func(context.Context, requestcontext.RequestContext, uint64) (sessionentity.Session, error) {
		return sess, nil
	}}, nil, nil, nil, nil, nil)
	allowed := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for _, tc := range []struct {
		route  string
		forced bool
		status int
	}{
		{"cameras.list", false, 204}, {"cameras.list", true, 403}, {"auth.me.get.other", true, 403},
		{"auth.logout", true, 204}, {"auth.me.password.change", true, 204}, {"auth.me.get", true, 204},
	} {
		sess.ForcePasswordChange = tc.forced
		req := httptest.NewRequest(http.MethodGet, "/v1/auth/me", nil)
		req.Header.Set("Authorization", "Bearer token")
		rr := httptest.NewRecorder()
		mw.WrapAuthWithFallback(tc.route, "", allowed, allowed).ServeHTTP(rr, req)
		if rr.Code != tc.status || tc.status == 403 && !strings.Contains(rr.Body.String(), "password_change_required") {
			t.Fatalf("route %s forced=%v status=%d", tc.route, tc.forced, rr.Code)
		}
	}
}

func TestMiddlewares_WrapAuth_UsesActiveSessionState(t *testing.T) {
	cfg := config.Config{}
	mw := New(cfg, fakeTokenVerifier{verifyFn: func(token string, now time.Time) (sessionentity.Session, error) {
		return sessionentity.Session{SessionID: 11, UserID: 22, RoleID: 33, ExpiresAt: now.Add(5 * time.Minute)}, nil
	}}, fakeSessionRepo{getFn: func(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (sessionentity.Session, error) {
		return sessionentity.Session{SessionID: sessionID, UserID: 22, RoleID: 44, IsActive: true, ExpiresAt: time.Now().UTC().Add(5 * time.Minute)}, nil
	}}, nil, nil, nil, nil, nil)

	h := mw.WrapAuth("auth.test", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if UserID(r) != 22 {
			t.Fatalf("user_id=%d", UserID(r))
		}
		if RoleID(r) != 44 {
			t.Fatalf("role_id=%d", RoleID(r))
		}
		if SessionID(r) != 11 {
			t.Fatalf("session_id=%d", SessionID(r))
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "http://example/private", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestMiddlewares_WrapAuth_AcceptsAccessTokenCookie(t *testing.T) {
	cfg := config.Config{AuthAccessCookieName: "access_cookie"}
	mw := New(cfg, fakeTokenVerifier{verifyFn: func(token string, now time.Time) (sessionentity.Session, error) {
		if token != "cookie-token" {
			t.Fatalf("token=%q", token)
		}
		return sessionentity.Session{SessionID: 11, UserID: 22, RoleID: 33, ExpiresAt: now.Add(5 * time.Minute)}, nil
	}}, fakeSessionRepo{getFn: func(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (sessionentity.Session, error) {
		return sessionentity.Session{SessionID: sessionID, UserID: 22, RoleID: 44, IsActive: true, ExpiresAt: time.Now().UTC().Add(5 * time.Minute)}, nil
	}}, nil, nil, nil, nil, nil)

	h := mw.WrapAuth("auth.test", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "http://example/private", nil)
	req.AddCookie(&http.Cookie{Name: "access_cookie", Value: "cookie-token"})
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestMiddlewares_WrapAuth_MapsMissingSessionToUnauthorized(t *testing.T) {
	cfg := config.Config{}
	mw := New(cfg, fakeTokenVerifier{verifyFn: func(token string, now time.Time) (sessionentity.Session, error) {
		return sessionentity.Session{SessionID: 11, UserID: 22, RoleID: 33, ExpiresAt: now.Add(5 * time.Minute)}, nil
	}}, fakeSessionRepo{getFn: func(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (sessionentity.Session, error) {
		return sessionentity.Session{}, interfaces.ErrNotFound
	}}, nil, nil, nil, nil, nil)

	h := mw.WrapAuth("auth.test", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "http://example/private", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rr.Code)
	}
}

type trackingLimiter struct {
	keys  []string
	allow bool
}

func (l *trackingLimiter) Allow(key string, _ time.Time) bool {
	l.keys = append(l.keys, key)
	return l.allow
}

func TestMiddlewares_WrapAuth_UsesRouteScopedSessionRateLimitKey(t *testing.T) {
	cfg := config.Config{}
	lim := &trackingLimiter{allow: true}
	mw := New(cfg, fakeTokenVerifier{verifyFn: func(token string, now time.Time) (sessionentity.Session, error) {
		return sessionentity.Session{SessionID: 11, UserID: 22, RoleID: 33, ExpiresAt: now.Add(5 * time.Minute)}, nil
	}}, fakeSessionRepo{getFn: func(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (sessionentity.Session, error) {
		return sessionentity.Session{SessionID: sessionID, UserID: 22, RoleID: 44, IsActive: true, ExpiresAt: time.Now().UTC().Add(5 * time.Minute)}, nil
	}}, nil, nil, nil, lim, nil)

	h := mw.WrapAuth("auth.me.get", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "http://example/private", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("status=%d", rr.Code)
	}
	if got, want := len(lim.keys), 1; got != want {
		t.Fatalf("rate limit keys=%d want=%d", got, want)
	}
	if got, want := lim.keys[0], "route:auth.me.get|session:11"; got != want {
		t.Fatalf("rate limit key=%q want=%q", got, want)
	}
}

func TestMiddlewares_WrapAuth_AdmissionGateRunsBeforeSessionLookup(t *testing.T) {
	admission := &trackingLimiter{allow: false}
	sessionCalls := 0
	tokenVerifier := fakeTokenVerifier{verifyFn: func(token string, now time.Time) (sessionentity.Session, error) {
		return sessionentity.Session{SessionID: 11, UserID: 22, ExpiresAt: now.Add(time.Minute)}, nil
	}}
	sessions := fakeSessionRepo{getFn: func(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (sessionentity.Session, error) {
		sessionCalls++
		return sessionentity.Session{}, nil
	}}
	mw := New(config.Config{}, tokenVerifier, sessions, nil, nil, nil, nil, nil, admission)
	h := mw.WrapAuth("auth.me.get", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not run when admission is denied")
	}))
	req := httptest.NewRequest(http.MethodGet, "http://example/private", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d want=%d", rr.Code, http.StatusTooManyRequests)
	}
	if sessionCalls != 0 {
		t.Fatalf("session database calls=%d want=0", sessionCalls)
	}
	if got, want := admission.keys, []string{"route:auth.me.get|session:11"}; len(got) != 1 || got[0] != want[0] {
		t.Fatalf("admission keys=%v want=%v", got, want)
	}
}

func TestMiddlewares_WrapAuth_InvalidTokenDoesNotConsumeAdmissionBudget(t *testing.T) {
	admission := &trackingLimiter{allow: false}
	mw := New(config.Config{}, fakeTokenVerifier{verifyFn: func(string, time.Time) (sessionentity.Session, error) {
		return sessionentity.Session{}, interfaces.ErrUnauthorized
	}}, fakeSessionRepo{}, nil, nil, nil, nil, nil, admission)
	h := mw.WrapAuth("auth.me.get", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not run for invalid token")
	}))
	req := httptest.NewRequest(http.MethodGet, "http://example/private", nil)
	req.Header.Set("Authorization", "Bearer invalid-token")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d want=%d", rr.Code, http.StatusUnauthorized)
	}
	if len(admission.keys) != 0 {
		t.Fatalf("invalid token consumed admission keys=%v", admission.keys)
	}
}

func TestMiddlewares_WrapAuth_KeepsPostSessionRateLimit(t *testing.T) {
	admission := &trackingLimiter{allow: true}
	limiter := &trackingLimiter{allow: false}
	sessionCalls := 0
	tokenVerifier := fakeTokenVerifier{verifyFn: func(token string, now time.Time) (sessionentity.Session, error) {
		return sessionentity.Session{SessionID: 11, UserID: 22, ExpiresAt: now.Add(time.Minute)}, nil
	}}
	sessions := fakeSessionRepo{getFn: func(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (sessionentity.Session, error) {
		sessionCalls++
		return sessionentity.Session{SessionID: sessionID, UserID: 22, RoleID: 44, IsActive: true, ExpiresAt: time.Now().UTC().Add(time.Minute)}, nil
	}}
	mw := New(config.Config{}, tokenVerifier, sessions, nil, nil, nil, limiter, nil, admission)
	h := mw.WrapAuth("auth.me.get", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not run when authenticated rate limit denies")
	}))
	req := httptest.NewRequest(http.MethodGet, "http://example/private", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d want=%d", rr.Code, http.StatusTooManyRequests)
	}
	if sessionCalls != 1 {
		t.Fatalf("session database calls=%d want=1", sessionCalls)
	}
	if len(limiter.keys) != 1 || limiter.keys[0] != "route:auth.me.get|session:11" {
		t.Fatalf("post-session limiter keys=%v", limiter.keys)
	}
}

func TestAuthLoginRateLimitKey_NormalizesUsernameAndIP(t *testing.T) {
	got := AuthLoginRateLimitKey(" Admin@VMS.com ", " 127.0.0.1 ")
	want := AuthLoginRateLimitKey("admin@vms.com", "127.0.0.1")
	if got != want {
		t.Fatalf("key mismatch: %q vs %q", got, want)
	}
	if strings.Contains(got, "admin@vms.com") {
		t.Fatalf("expected username digest in key, got %q", got)
	}
}

func TestAuthRefreshRateLimitKey_HashesToken(t *testing.T) {
	got := AuthRefreshRateLimitKey(" token-value ", " 127.0.0.1 ")
	want := AuthRefreshRateLimitKey("token-value", "127.0.0.1")
	if got != want {
		t.Fatalf("key mismatch: %q vs %q", got, want)
	}
	if strings.Contains(got, "token-value") {
		t.Fatalf("expected refresh token digest in key, got %q", got)
	}
}

type hijackableRecorder struct {
	*httptest.ResponseRecorder
	hijacked bool
}

func (h *hijackableRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h.hijacked = true
	server, client := net.Pipe()
	reader := bufio.NewReader(server)
	writer := bufio.NewWriter(server)
	_ = client.Close()
	return server, bufio.NewReadWriter(reader, writer), nil
}

func (h *hijackableRecorder) Flush() {}

func TestCaptureStatusWriter_DelegatesHijack(t *testing.T) {
	rr := &hijackableRecorder{ResponseRecorder: httptest.NewRecorder()}
	cw := &captureStatusWriter{ResponseWriter: rr, status: http.StatusOK}

	conn, rw, err := cw.Hijack()
	if err != nil {
		t.Fatalf("Hijack() err=%v", err)
	}
	if !rr.hijacked {
		t.Fatalf("expected hijack delegation")
	}
	if conn == nil || rw == nil {
		t.Fatalf("expected hijack result")
	}
	_ = conn.Close()
}
