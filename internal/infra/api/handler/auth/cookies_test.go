package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/config"
)

func TestWriteAuthCookies_SetsHttpOnlyCookies(t *testing.T) {
	rr := httptest.NewRecorder()
	cfg := config.Config{
		AccessTokenTTLSeconds:  900,
		RefreshTokenTTLSeconds: 3600,
		AuthAccessCookieName:   "access_cookie",
		AuthRefreshCookieName:  "refresh_cookie",
		AuthCookiePath:         "/",
		AuthCookieSameSite:     "Lax",
	}

	writeAuthCookies(rr, cfg, "access-value", "refresh-value")

	resp := rr.Result()
	cookies := resp.Cookies()
	if len(cookies) != 2 {
		t.Fatalf("cookies=%d want=2", len(cookies))
	}

	if cookies[0].Name != "access_cookie" || cookies[0].Value != "access-value" || !cookies[0].HttpOnly {
		t.Fatalf("unexpected access cookie: %#v", cookies[0])
	}
	if cookies[1].Name != "refresh_cookie" || cookies[1].Value != "refresh-value" || !cookies[1].HttpOnly {
		t.Fatalf("unexpected refresh cookie: %#v", cookies[1])
	}
}

func TestClearAuthCookies_ExpiresCookies(t *testing.T) {
	rr := httptest.NewRecorder()
	cfg := config.Config{
		AuthAccessCookieName:  "access_cookie",
		AuthRefreshCookieName: "refresh_cookie",
		AuthCookiePath:        "/",
		AuthCookieSameSite:    "Lax",
	}

	clearAuthCookies(rr, cfg)

	resp := rr.Result()
	cookies := resp.Cookies()
	if len(cookies) != 2 {
		t.Fatalf("cookies=%d want=2", len(cookies))
	}

	for _, cookie := range cookies {
		if cookie.MaxAge >= 0 {
			t.Fatalf("expected expired cookie, got %#v", cookie)
		}
	}
}

func TestReadRefreshTokenRequest_UsesCookieWhenBodyIsEmpty(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "http://example.test/v1/auth/refresh", nil)
	req.AddCookie(&http.Cookie{Name: "refresh_cookie", Value: "cookie-refresh"})

	refreshReq, httpErr := readRefreshTokenRequest(req, "refresh_cookie")
	if httpErr != nil {
		t.Fatalf("httpErr=%v", httpErr)
	}
	if refreshReq.RefreshToken != "cookie-refresh" {
		t.Fatalf("refresh_token=%q", refreshReq.RefreshToken)
	}
}

func TestReadRefreshTokenRequest_PrefersBodyOverCookie(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "http://example.test/v1/auth/refresh", strings.NewReader(`{"refresh_token":"body-refresh"}`))
	req.AddCookie(&http.Cookie{Name: "refresh_cookie", Value: "cookie-refresh"})

	refreshReq, httpErr := readRefreshTokenRequest(req, "refresh_cookie")
	if httpErr != nil {
		t.Fatalf("httpErr=%v", httpErr)
	}
	if refreshReq.RefreshToken != "body-refresh" {
		t.Fatalf("refresh_token=%q", refreshReq.RefreshToken)
	}
}
