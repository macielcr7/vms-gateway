package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/config"
	handlershared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
)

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
