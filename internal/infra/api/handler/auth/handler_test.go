package auth

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	authuc "github.com/macielcr7/vms-gateway/internal/application/usecase/auth"
	iamuc "github.com/macielcr7/vms-gateway/internal/application/usecase/iam"
	"github.com/macielcr7/vms-gateway/internal/config"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	authuser "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/auth_user"
	sessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	iamuser "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	sessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/session"
	userrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/user"
	handlershared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/service/shared/authjwt"
)

func TestHandler_PostV1AuthLogout_AuthenticatesAccessOrRefresh(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	signer := authjwt.HS256Service{Secret: []byte("fixture-signing-secret")}
	activeAccess, _, err := signer.SignAccessToken(42, 7, 1, time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	expiredAccess, _, err := signer.SignAccessToken(99, 7, 1, time.Minute, now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}

	const refresh = "fixture-refresh"
	for _, tt := range []struct {
		name        string
		access      string
		bearer      string
		refresh     string
		fetchSite   string
		origin      string
		lookupError error
		revokeError error
		wantStatus  int
		wantLookup  bool
		wantRevoke  bool
	}{
		{name: "absent access cookie", refresh: refresh, wantStatus: http.StatusNoContent, wantLookup: true, wantRevoke: true},
		{name: "expired access cookie", access: expiredAccess, refresh: refresh, wantStatus: http.StatusNoContent, wantLookup: true, wantRevoke: true},
		{name: "active access cookie", access: activeAccess, wantStatus: http.StatusNoContent, wantRevoke: true},
		{name: "bearer compatibility", bearer: activeAccess, wantStatus: http.StatusNoContent, wantRevoke: true},
		{name: "invalid explicit bearer", bearer: "invalid", refresh: refresh, wantStatus: http.StatusUnauthorized},
		{name: "unrecognized refresh", access: expiredAccess, refresh: "invalid", wantStatus: http.StatusUnauthorized, wantLookup: true},
		{name: "refresh store unavailable", refresh: refresh, lookupError: interfaces.ErrUnavailable, wantStatus: http.StatusServiceUnavailable, wantLookup: true},
		{name: "revocation unavailable", refresh: refresh, revokeError: interfaces.ErrUnavailable, wantStatus: http.StatusServiceUnavailable, wantLookup: true, wantRevoke: true},
		{name: "cross-site browser", refresh: refresh, fetchSite: "cross-site", wantStatus: http.StatusForbidden},
		{name: "different origin", refresh: refresh, origin: "https://other.example.test", wantStatus: http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &logoutSessionRepo{
				refreshHash: fmt.Sprintf("%x", sha256.Sum256([]byte(refresh))),
				session: sessionentity.Session{
					SessionID: 42,
					UserID:    7,
					RoleID:    1,
					IsActive:  true,
					ExpiresAt: now.Add(time.Hour),
				},
				lookupError: tt.lookupError,
				revokeError: tt.revokeError,
			}
			cfg := config.Config{AuthAccessCookieName: "access_cookie", AuthRefreshCookieName: "refresh_cookie", AuthCookieSecure: true}
			h := New(handlershared.NewContext(cfg, handlershared.Dependencies{
				TokenVerifier: signer,
				AuthSessions:  repo,
				AuthUC:        authuc.Usecase{Sessions: repo, TokenSigner: signer},
			}))
			rr := httptest.NewRecorder()
			router := gin.New()
			router.POST("/v1/auth/logout", h.PostV1AuthLogout)
			req := httptest.NewRequest(http.MethodPost, "https://admin.example.test/v1/auth/logout", nil)
			if tt.access != "" {
				req.AddCookie(&http.Cookie{Name: cfg.AuthAccessCookieName, Value: tt.access})
			}
			if tt.refresh != "" {
				req.AddCookie(&http.Cookie{Name: cfg.AuthRefreshCookieName, Value: tt.refresh})
			}
			if tt.bearer != "" {
				req.Header.Set("Authorization", "Bearer "+tt.bearer)
			}
			req.Header.Set("Origin", tt.origin)
			req.Header.Set("Sec-Fetch-Site", tt.fetchSite)
			router.ServeHTTP(rr, req)

			if rr.Code != tt.wantStatus {
				t.Fatalf("status=%d, body=%s", rr.Code, rr.Body.String())
			}
			if repo.refreshLookedUp != tt.wantLookup || (repo.revokedSessionID != 0) != tt.wantRevoke {
				t.Fatalf("lookup=%v, revoked session=%d", repo.refreshLookedUp, repo.revokedSessionID)
			}
			cookies := rr.Result().Cookies()
			if tt.wantStatus == http.StatusNoContent {
				if repo.session.IsActive || repo.revokedSessionID != repo.session.SessionID {
					t.Fatal("expected the authenticated session to be revoked")
				}
				if len(cookies) != 2 || rr.Body.Len() != 0 {
					t.Fatalf("unexpected success response: cookies=%d, body=%s", len(cookies), rr.Body.String())
				}
				for _, cookie := range cookies {
					if cookie.MaxAge != -1 || cookie.Value != "" || !cookie.HttpOnly || !cookie.Secure {
						t.Errorf("cookie %q was not expired with the expected settings", cookie.Name)
					}
				}
			} else if len(cookies) != 0 || !repo.session.IsActive {
				t.Fatal("expected failed logout to preserve the session and cookies")
			}
		})
	}
}

type logoutSessionRepo struct {
	sessionrepo.RefreshRepository
	refreshHash      string
	session          sessionentity.Session
	lookupError      error
	revokeError      error
	refreshLookedUp  bool
	revokedSessionID uint64
}

func (r *logoutSessionRepo) GetSession(_ context.Context, _ requestcontext.RequestContext, sessionID uint64) (sessionentity.Session, error) {
	if sessionID != r.session.SessionID {
		return sessionentity.Session{}, interfaces.ErrNotFound
	}
	return r.session, nil
}

func (r *logoutSessionRepo) GetSessionByRefreshTokenHash(_ context.Context, _ requestcontext.RequestContext, hash string) (sessionentity.Session, error) {
	r.refreshLookedUp = true
	if r.lookupError != nil {
		return sessionentity.Session{}, r.lookupError
	}
	if hash != r.refreshHash || !r.session.IsActive {
		return sessionentity.Session{}, interfaces.ErrNotFound
	}
	return r.session, nil
}

func (r *logoutSessionRepo) LogoutSession(_ context.Context, _ requestcontext.RequestContext, sessionID uint64) (bool, error) {
	r.revokedSessionID = sessionID
	if r.revokeError != nil {
		return false, r.revokeError
	}
	if sessionID != r.session.SessionID {
		return false, interfaces.ErrNotFound
	}
	r.session.IsActive = false
	return true, nil
}

type forcedPasswordRepo struct {
	logoutSessionRepo
	userrepo.Repository
	userReads int
}

func (r *forcedPasswordRepo) AuthenticateUser(context.Context, requestcontext.RequestContext, string, string) (authuser.AuthUser, error) {
	return authuser.AuthUser{UserID: 7, RoleID: 1, ForcePasswordChange: true, AuthGeneration: 9}, nil
}

func (r *forcedPasswordRepo) CreateSession(_ context.Context, _ requestcontext.RequestContext, userID, generation uint64, hash string, expiresAt time.Time, _, _ string) (uint64, error) {
	if userID != 7 || generation != 9 {
		return 0, interfaces.ErrUnauthorized
	}
	r.session = sessionentity.Session{SessionID: 42, UserID: 7, RoleID: 1, IsActive: true, ExpiresAt: expiresAt, ForcePasswordChange: true}
	r.refreshHash = hash
	return 42, nil
}

func (r *forcedPasswordRepo) GetUser(_ context.Context, _ requestcontext.RequestContext, id uint64) (iamuser.User, error) {
	r.userReads++
	return iamuser.User{ID: id, Email: "operator@example.test", RoleID: 1, ForcePasswordChange: true}, nil
}

func (r *forcedPasswordRepo) UpdateUser(_ context.Context, _ requestcontext.RequestContext, id uint64, patch iamuser.UserPatch) (iamuser.User, error) {
	if id != 7 || patch.PasswordSessionID != 42 || patch.ForcePasswordChange == nil || *patch.ForcePasswordChange || patch.Password == nil {
		return iamuser.User{}, interfaces.ErrInvalidArgument
	}
	r.session.IsActive = false
	return iamuser.User{ID: id, Email: "operator@example.test", RoleID: 1}, nil
}

func TestForcedPasswordLoginAndSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, action := range []string{"password", "logout"} {
		t.Run(action, func(t *testing.T) {
			repo := &forcedPasswordRepo{}
			cfg := config.Config{AuthAccessCookieName: "access", AuthRefreshCookieName: "refresh", AccessTokenTTLSeconds: 60, RefreshTokenTTLSeconds: 600}
			signer := authjwt.HS256Service{Secret: []byte("fixture-signing-secret")}
			ctx := handlershared.NewContext(cfg, handlershared.Dependencies{
				TokenVerifier: signer, AuthSessions: repo,
				AuthUC: authuc.Usecase{AuthUsers: repo, Sessions: repo, TokenSigner: signer, AccessTTL: time.Minute, RefreshTTL: 10 * time.Minute},
				IamUC:  iamuc.Usecase{Users: repo},
			})
			h := New(ctx)
			router := gin.New()
			router.POST("/v1/auth/login", h.PostV1AuthLogin)
			router.POST("/v1/auth/refresh", h.PostV1AuthRefresh)
			router.GET("/v1/auth/me", h.GetV1AuthMe)
			router.PATCH("/v1/auth/me/password", h.PatchV1AuthMePassword)
			router.POST("/v1/auth/logout", h.PostV1AuthLogout)
			router.GET("/v1/private", gin.WrapH(ctx.Mw.WrapAuth("private", "", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}))))
			var cookies []*http.Cookie
			call := func(method, path, body string, want int) *httptest.ResponseRecorder {
				t.Helper()
				req := httptest.NewRequest(method, path, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				for _, cookie := range cookies {
					req.AddCookie(cookie)
				}
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				if rec.Code != want {
					t.Fatalf("%s: got %d, want %d", path, rec.Code, want)
				}
				if want == http.StatusForbidden && (!strings.Contains(rec.Body.String(), "password_change_required") || len(rec.Result().Cookies()) != 0) {
					t.Fatal("expected a restricted response without new cookies")
				}
				return rec
			}
			cookies = call("POST", "/v1/auth/login", `{"username":"operator","password":"fixture"}`, 200).Result().Cookies()
			if len(cookies) != 2 {
				t.Fatal("login should open a restricted session")
			}
			call("GET", "/v1/private", "", 403)
			call("POST", "/v1/auth/refresh", "", 403)
			if repo.userReads != 0 {
				t.Fatal("protected routes and refresh must use the current session alone")
			}
			body := call("GET", "/v1/auth/me", "", 200).Body.String()
			if !strings.Contains(body, `"force_password_change":true`) || strings.Contains(body, "permissions") {
				t.Fatalf("unexpected restricted profile %s", body)
			}
			var end *httptest.ResponseRecorder
			if action == "password" {
				end = call("PATCH", "/v1/auth/me/password", `{"password":"changed"}`, 200)
			} else {
				end = call("POST", "/v1/auth/logout", "", 204)
			}
			if repo.userReads != 1 || repo.session.IsActive || len(end.Result().Cookies()) != 2 {
				t.Fatal("session should end without another user lookup")
			}
			for _, c := range end.Result().Cookies() {
				if c.Value != "" || c.MaxAge >= 0 {
					t.Fatal("stale cookie left behind")
				}
			}
			call("GET", "/v1/auth/me", "", 401)
			call("POST", "/v1/auth/refresh", "", 401)
		})
	}
}

func TestLoginRequestDTO_Normalize(t *testing.T) {
	r := &loginRequestDTO{Username: "  u  ", Password: "p"}
	r.Normalize()
	if r.Username != "u" {
		t.Fatalf("username=%q", r.Username)
	}
}

func TestRefreshTokenRequestDTO_Normalize(t *testing.T) {
	r := &refreshTokenRequestDTO{RefreshToken: "  tok  "}
	r.Normalize()
	if r.RefreshToken != "tok" {
		t.Fatalf("refresh_token=%q", r.RefreshToken)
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

func TestHandler_PostV1AuthLogin_UsesAuthRateLimiter(t *testing.T) {
	gin.SetMode(gin.TestMode)

	publicLimiter := &trackingLimiter{allow: false}
	authLimiter := &trackingLimiter{allow: false}
	ctx := handlershared.NewContext(config.Config{TrustedProxyCIDRs: []string{"10.0.0.0/8"}}, handlershared.Dependencies{
		PublicLimiter: publicLimiter,
		AuthLimiter:   authLimiter,
	})
	h := New(ctx)

	rr := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rr)
	req := httptest.NewRequest(http.MethodPost, "http://example.test/v1/auth/login", strings.NewReader(`{"username":"admin","password":"secret"}`))
	req.RemoteAddr = "10.1.2.3:4567"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "203.0.113.10")
	c.Request = req

	h.PostV1AuthLogin(c)

	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if got := len(publicLimiter.keys); got != 0 {
		t.Fatalf("public limiter should be bypassed, keys=%v", publicLimiter.keys)
	}
	if got := len(authLimiter.keys); got != 1 {
		t.Fatalf("auth limiter keys=%v", authLimiter.keys)
	}
	if !strings.Contains(authLimiter.keys[0], "scope:login|user:") || !strings.Contains(authLimiter.keys[0], "ip:203.0.113.10") {
		t.Fatalf("auth limiter key=%q", authLimiter.keys[0])
	}
	if !strings.Contains(rr.Body.String(), `"code":"rate_limited"`) {
		t.Fatalf("body=%s", rr.Body.String())
	}
}

func TestHandler_PostV1AuthRefresh_UsesAuthRateLimiter(t *testing.T) {
	gin.SetMode(gin.TestMode)

	publicLimiter := &trackingLimiter{allow: false}
	authLimiter := &trackingLimiter{allow: false}
	ctx := handlershared.NewContext(config.Config{TrustedProxyCIDRs: []string{"10.0.0.0/8"}}, handlershared.Dependencies{
		PublicLimiter: publicLimiter,
		AuthLimiter:   authLimiter,
	})
	h := New(ctx)

	rr := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rr)
	req := httptest.NewRequest(http.MethodPost, "http://example.test/v1/auth/refresh", strings.NewReader(`{"refresh_token":"token-value"}`))
	req.RemoteAddr = "10.1.2.3:4567"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "203.0.113.11")
	c.Request = req

	h.PostV1AuthRefresh(c)

	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if got := len(publicLimiter.keys); got != 0 {
		t.Fatalf("public limiter should be bypassed, keys=%v", publicLimiter.keys)
	}
	if got := len(authLimiter.keys); got != 1 {
		t.Fatalf("auth limiter keys=%v", authLimiter.keys)
	}
	if !strings.Contains(authLimiter.keys[0], "scope:refresh|refresh:") || !strings.Contains(authLimiter.keys[0], "ip:203.0.113.11") {
		t.Fatalf("auth limiter key=%q", authLimiter.keys[0])
	}
	if strings.Contains(authLimiter.keys[0], "token-value") {
		t.Fatalf("refresh key should not contain raw token: %q", authLimiter.keys[0])
	}
	if !strings.Contains(rr.Body.String(), `"code":"rate_limited"`) {
		t.Fatalf("body=%s", rr.Body.String())
	}
}

func TestHandler_PostV1AuthRefresh_ConcurrentRequestsOnlySetWinnerCookies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const refreshCookie = "refresh_cookie"
	const presentedToken = "fixture-presented-token"
	oldHash := fmt.Sprintf("%x", sha256.Sum256([]byte(presentedToken)))
	repo := &refreshRaceRepo{
		currentHash: oldHash,
		ready:       make(chan struct{}, 2),
		start:       make(chan struct{}),
		sendWinner:  make(chan struct{}),
	}
	cfg := config.Config{
		AuthAccessCookieName:   "access_cookie",
		AuthRefreshCookieName:  refreshCookie,
		AccessTokenTTLSeconds:  900,
		RefreshTokenTTLSeconds: 3600,
	}
	handler := New(handlershared.NewContext(cfg, handlershared.Dependencies{
		AuthUC: authuc.Usecase{
			Sessions:    repo,
			TokenSigner: authjwt.HS256Service{Secret: []byte("fixture-signing-secret")},
			AccessTTL:   15 * time.Minute,
			RefreshTTL:  time.Hour,
		},
	}))
	router := gin.New()
	router.POST("/v1/auth/refresh", handler.PostV1AuthRefresh)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	completed := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", nil).WithContext(ctx)
			req.AddCookie(&http.Cookie{Name: refreshCookie, Value: presentedToken})
			router.ServeHTTP(rr, req)
			completed <- rr
		}()
	}
	for range 2 {
		select {
		case <-repo.ready:
		case <-ctx.Done():
			t.Fatal("both requests must reach the conditional update")
		}
	}
	close(repo.start)

	var loser *httptest.ResponseRecorder
	select {
	case loser = <-completed:
	case <-ctx.Done():
		t.Fatal("losing response did not finish")
	}
	if loser.Code != http.StatusConflict || len(loser.Result().Cookies()) != 0 || !strings.Contains(loser.Body.String(), `"code":"refresh_not_current"`) {
		t.Fatalf("conflict status=%d cookie count=%d", loser.Code, len(loser.Result().Cookies()))
	}
	close(repo.sendWinner)
	var winner *httptest.ResponseRecorder
	select {
	case winner = <-completed:
	case <-ctx.Done():
		t.Fatal("winning response did not finish")
	}
	cookies := winner.Result().Cookies()
	if winner.Code != http.StatusOK || len(cookies) != 2 {
		t.Fatalf("winner status=%d cookie count=%d", winner.Code, len(cookies))
	}
	var rotatedHash string
	for _, cookie := range cookies {
		if cookie.Name == refreshCookie {
			rotatedHash = fmt.Sprintf("%x", sha256.Sum256([]byte(cookie.Value)))
		}
	}
	if rotatedHash == oldHash || rotatedHash != repo.currentHash {
		t.Fatal("winner refresh cookie must match the persisted replacement")
	}
}

type refreshRaceRepo struct {
	sessionrepo.RefreshRepository
	mu          sync.Mutex
	currentHash string
	ready       chan struct{}
	start       chan struct{}
	sendWinner  chan struct{}
}

func (r *refreshRaceRepo) GetSessionByRefreshTokenHash(_ context.Context, _ requestcontext.RequestContext, hash string) (sessionentity.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if hash != r.currentHash {
		return sessionentity.Session{}, interfaces.ErrNotFound
	}
	return sessionentity.Session{SessionID: 42, UserID: 7, RoleID: 1, IsActive: true, ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func (r *refreshRaceRepo) RotateSessionRefreshTokenIfCurrent(ctx context.Context, _ requestcontext.RequestContext, sessionID uint64, expectedHash, refreshHash string, _ time.Time) (bool, error) {
	r.ready <- struct{}{}
	select {
	case <-r.start:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	r.mu.Lock()
	if sessionID != 42 || expectedHash != r.currentHash {
		r.mu.Unlock()
		return false, nil
	}
	r.currentHash = refreshHash
	r.mu.Unlock()
	select {
	case <-r.sendWinner:
		return true, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}
