package auth

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/config"
)

func TestReadSSOStateCookieRejectsTamperedState(t *testing.T) {
	cfg := config.Config{JwtSecret: "state-test-key", AuthSSOStateCookieName: "state", AuthSSOStateTTLSeconds: 60}
	payload := ssoStatePayload{State: "initial-state", IssuerURL: "https://issuer.test", ExpiresAt: time.Now().Add(time.Minute)}
	recorder := httptest.NewRecorder()
	if err := writeSSOStateCookie(recorder, cfg, payload); err != nil {
		t.Fatal(err)
	}
	cookie := recorder.Result().Cookies()[0]
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.AddCookie(cookie)
	if decoded, ok := readSSOStateCookie(request, cfg); !ok || decoded.State != payload.State || decoded.IssuerURL != payload.IssuerURL {
		t.Fatalf("could not decode valid signed state: %#v", decoded)
	}
	value, signature, _ := strings.Cut(cookie.Value, ".")
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	modified := base64.RawURLEncoding.EncodeToString([]byte(strings.ReplaceAll(string(decoded), "initial-state", "different-state")))
	request = httptest.NewRequest(http.MethodGet, "/", nil)
	request.AddCookie(&http.Cookie{Name: cookie.Name, Value: modified + "." + signature})
	if _, ok := readSSOStateCookie(request, cfg); ok {
		t.Fatal("modified state accepted with the original signature")
	}
}

func TestNormalizeSSOReturnToKeepsSameOrigin(t *testing.T) {
	for _, tc := range []struct{ input, expected string }{
		{"https://example.test", "/"},
		{"//example.test", "/"},
		{`/\example.test`, "/"},
		{"/%5cexample.test", "/"},
		{"/%2fexample.test", "/"},
		{"/dashboard?camera=9", "/dashboard?camera=9"},
	} {
		if actual := normalizeSSOReturnTo(tc.input); actual != tc.expected {
			t.Errorf("return to %q = %q, expected %q", tc.input, actual, tc.expected)
		}
	}
}
