package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/config"
)

type ssoStatePayload struct {
	ProviderID   string    `json:"provider_id"`
	State        string    `json:"state"`
	CodeVerifier string    `json:"code_verifier"`
	Nonce        string    `json:"nonce"`
	ReturnTo     string    `json:"return_to"`
	ExpiresAt    time.Time `json:"expires_at"`
}

func writeSSOStateCookie(w http.ResponseWriter, cfg config.Config, payload ssoStatePayload) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	writeCookie(w, &http.Cookie{
		Name:     strings.TrimSpace(cfg.AuthSSOStateCookieName),
		Value:    base64.RawURLEncoding.EncodeToString(raw),
		Path:     normalizedCookiePath(cfg),
		Domain:   strings.TrimSpace(cfg.AuthCookieDomain),
		MaxAge:   cfg.AuthSSOStateTTLSeconds,
		Expires:  time.Now().UTC().Add(time.Duration(cfg.AuthSSOStateTTLSeconds) * time.Second),
		HttpOnly: true,
		Secure:   cfg.AuthCookieSecure,
		SameSite: authCookieSameSite(cfg.AuthCookieSameSite),
	})
	return nil
}

func readSSOStateCookie(r *http.Request, cfg config.Config) (ssoStatePayload, bool) {
	encoded := readCookieValue(r, cfg.AuthSSOStateCookieName)
	if encoded == "" {
		return ssoStatePayload{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return ssoStatePayload{}, false
	}
	var payload ssoStatePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ssoStatePayload{}, false
	}
	if payload.ExpiresAt.IsZero() || time.Now().UTC().After(payload.ExpiresAt.UTC()) {
		return ssoStatePayload{}, false
	}
	return payload, true
}

func clearSSOStateCookie(w http.ResponseWriter, cfg config.Config) {
	writeCookie(w, &http.Cookie{
		Name:     strings.TrimSpace(cfg.AuthSSOStateCookieName),
		Value:    "",
		Path:     normalizedCookiePath(cfg),
		Domain:   strings.TrimSpace(cfg.AuthCookieDomain),
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
		HttpOnly: true,
		Secure:   cfg.AuthCookieSecure,
		SameSite: authCookieSameSite(cfg.AuthCookieSameSite),
	})
}

func generateSSORandomToken(size int) (string, error) {
	if size <= 0 {
		size = 32
	}
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func ssoCodeChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(verifier)))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func normalizeSSOReturnTo(raw string) string {
	value := strings.TrimSpace(raw)
	switch {
	case value == "":
		return "/"
	case !strings.HasPrefix(value, "/"):
		return "/"
	case strings.HasPrefix(value, "//"):
		return "/"
	default:
		return value
	}
}
