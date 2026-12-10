package auth

import (
	"net/http"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/config"
)

func writeAuthCookies(w http.ResponseWriter, cfg config.Config, accessToken, refreshToken string) {
	writeCookie(w, buildAuthCookie(cfg.AuthAccessCookieName, accessToken, cfg, time.Duration(cfg.AccessTokenTTLSeconds)*time.Second))
	writeCookie(w, buildAuthCookie(cfg.AuthRefreshCookieName, refreshToken, cfg, time.Duration(cfg.RefreshTokenTTLSeconds)*time.Second))
}

func clearAuthCookies(w http.ResponseWriter, cfg config.Config) {
	writeCookie(w, clearCookie(cfg.AuthAccessCookieName, cfg))
	writeCookie(w, clearCookie(cfg.AuthRefreshCookieName, cfg))
}

func buildAuthCookie(name, value string, cfg config.Config, ttl time.Duration) *http.Cookie {
	return &http.Cookie{
		Name:     strings.TrimSpace(name),
		Value:    value,
		Path:     normalizedCookiePath(cfg),
		Domain:   strings.TrimSpace(cfg.AuthCookieDomain),
		MaxAge:   int(ttl.Seconds()),
		Expires:  time.Now().UTC().Add(ttl),
		HttpOnly: true,
		Secure:   cfg.AuthCookieSecure,
		SameSite: authCookieSameSite(cfg.AuthCookieSameSite),
	}
}

func clearCookie(name string, cfg config.Config) *http.Cookie {
	return &http.Cookie{
		Name:     strings.TrimSpace(name),
		Value:    "",
		Path:     normalizedCookiePath(cfg),
		Domain:   strings.TrimSpace(cfg.AuthCookieDomain),
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
		HttpOnly: true,
		Secure:   cfg.AuthCookieSecure,
		SameSite: authCookieSameSite(cfg.AuthCookieSameSite),
	}
}

func readCookieValue(r *http.Request, name string) string {
	if r == nil {
		return ""
	}

	cookie, err := r.Cookie(strings.TrimSpace(name))
	if err != nil {
		return ""
	}

	return strings.TrimSpace(cookie.Value)
}

func normalizedCookiePath(cfg config.Config) string {
	path := strings.TrimSpace(cfg.AuthCookiePath)
	if path == "" {
		return "/"
	}
	return path
}

func authCookieSameSite(raw string) http.SameSite {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "strict":
		return http.SameSiteStrictMode
	case "none":
		return http.SameSiteNoneMode
	case "lax":
		fallthrough
	default:
		return http.SameSiteLaxMode
	}
}

func writeCookie(w http.ResponseWriter, cookie *http.Cookie) {
	if w == nil || cookie == nil || strings.TrimSpace(cookie.Name) == "" {
		return
	}

	http.SetCookie(w, cookie)
}
