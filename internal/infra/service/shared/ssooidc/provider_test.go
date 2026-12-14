package ssooidc

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
)

const (
	fixtureSubject  = "Subject-A"
	fixtureEmail    = "operator@company.test"
	fixtureRedirect = "https://admin.example.test/v1/auth/sso/corporate/callback"
	fixtureClientID = "vms-test-client"
	fixtureSecret   = "vms-test-client-secret"
)

func TestExchangeCodeValidatesNonceAndUserInfoSubject(t *testing.T) {
	for _, tc := range []struct {
		name          string
		tokenClaims   map[string]any
		userInfo      map[string]any
		unauthorized  bool
		email         string
		emailVerified bool
	}{
		{name: "positive verified claim", tokenClaims: map[string]any{"email_verified": true}, email: fixtureEmail, emailVerified: true},
		{name: "missing claim", email: fixtureEmail},
		{name: "string is not positive evidence", tokenClaims: map[string]any{"email_verified": "true"}, email: fixtureEmail},
		{name: "false in token overrides UserInfo", tokenClaims: map[string]any{"email_verified": false}, userInfo: map[string]any{"email": fixtureEmail, "email_verified": true}, email: fixtureEmail},
		{name: "UserInfo cannot verify a different email", userInfo: map[string]any{"email": "someone@company.test", "email_verified": true}, email: fixtureEmail},
		{name: "verified UserInfo evidence for the same email", userInfo: map[string]any{"email": fixtureEmail, "email_verified": true}, email: fixtureEmail, emailVerified: true},
		{name: "standalone token verification cannot verify UserInfo email", tokenClaims: map[string]any{"email": nil, "email_verified": true}, userInfo: map[string]any{"email": fixtureEmail}, email: fixtureEmail},
		{name: "no email needed for pre-linked account", tokenClaims: map[string]any{"email": nil}},
		{name: "mismatched nonce", tokenClaims: map[string]any{"nonce": "different-nonce"}, unauthorized: true},
		{name: "missing nonce", tokenClaims: map[string]any{"nonce": nil}, unauthorized: true},
		{name: "empty subject", tokenClaims: map[string]any{"sub": ""}, unauthorized: true},
		{name: "userinfo subject differs in case", userInfo: map[string]any{"sub": "subject-a"}, unauthorized: true},
		{name: "userinfo subject differs in whitespace", userInfo: map[string]any{"sub": fixtureSubject + " "}, unauthorized: true},
		{name: "userinfo subject is missing", userInfo: map[string]any{"sub": nil}, unauthorized: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newOIDCFixture(t, tc.tokenClaims, tc.userInfo)
			provider := fixture.provider()
			const nonce = "expected-nonce"
			const verifier = "expected-code-verifier"
			ctx := context.Background()
			authorize, err := provider.AuthorizationURL(ctx, "expected-state", fixtureCodeChallenge(verifier), nonce)
			if err != nil {
				t.Fatal(err)
			}
			code, state := fixture.authorize(t, authorize)
			if state != "expected-state" {
				t.Fatalf("state = %q", state)
			}
			identity, err := provider.ExchangeCode(ctx, code, verifier, nonce)
			if tc.unauthorized {
				if !errors.Is(err, interfaces.ErrUnauthorized) {
					t.Fatalf("expected unauthorized, got %#v, %v", identity, err)
				}
				return
			}
			if err != nil || identity.Subject != fixtureSubject || identity.Email != tc.email || identity.EmailVerified != tc.emailVerified {
				t.Fatalf("unexpected identity %#v, err=%v", identity, err)
			}
		})
	}
}

func TestCheckConnectionRejectsDiscoveryRedirectAndInsecureEndpoints(t *testing.T) {
	fixture := newOIDCFixture(t, nil, nil)
	provider := fixture.provider()
	if err := provider.CheckConnection(context.Background()); err != nil {
		t.Fatalf("HTTPS discovery failed: %v", err)
	}
	for _, path := range []string{"/redirecting", "/insecure-endpoint"} {
		provider := fixture.provider()
		provider.cfg.IssuerURL += path
		if err := provider.CheckConnection(context.Background()); !errors.Is(err, interfaces.ErrUnavailable) {
			t.Fatalf("discovery for %q error = %v", path, err)
		}
	}
	fixture.mu.Lock()
	redirected := fixture.redirectedRequests
	fixture.mu.Unlock()
	if redirected != 0 {
		t.Fatal("the discovery client followed the redirect")
	}
}

type fixtureGrant struct {
	nonce         string
	codeChallenge string
}

type oidcFixture struct {
	server             *httptest.Server
	key                *rsa.PrivateKey
	tokenClaims        map[string]any
	userInfo           map[string]any
	mu                 sync.Mutex
	grants             map[string]fixtureGrant
	authorizations     int
	tokenRequests      int
	redirectedRequests int
}

func newOIDCFixture(t *testing.T, tokenClaims, userInfo map[string]any) *oidcFixture {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	fixture := &oidcFixture{key: key, tokenClaims: tokenClaims, userInfo: userInfo, grants: make(map[string]fixtureGrant)}
	fixture.server = httptest.NewTLSServer(http.HandlerFunc(fixture.serve))
	t.Cleanup(fixture.server.Close)
	return fixture
}

func (f *oidcFixture) provider() *Provider {
	provider := New(Config{
		Enabled:      true,
		ProviderID:   "corporate",
		IssuerURL:    f.server.URL,
		ClientID:     fixtureClientID,
		ClientSecret: fixtureSecret,
		RedirectURL:  fixtureRedirect,
		TrustedHosts: []string{strings.TrimPrefix(f.server.URL, "https://")},
	})
	f.trustTestCertificate(provider)
	return provider
}

func (f *oidcFixture) trustTestCertificate(provider *Provider) {
	serverTransport := f.server.Client().Transport.(*http.Transport)
	provider.network.client.Transport.(secureOIDCTransport).transport.TLSClientConfig = serverTransport.TLSClientConfig.Clone()
}

func (f *oidcFixture) serve(w http.ResponseWriter, r *http.Request) {
	issuer := "https://" + r.Host
	if path, ok := strings.CutSuffix(r.URL.Path, "/.well-known/openid-configuration"); ok {
		if path == "/redirecting" {
			http.Redirect(w, r, issuer+"/redirect-target", http.StatusTemporaryRedirect)
			return
		}
		jwksURI := issuer + "/keys"
		if path == "/insecure-endpoint" {
			jwksURI = "http://" + r.Host + "/keys"
		}
		writeFixtureJSON(w, map[string]any{
			"issuer": issuer + path, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token",
			"jwks_uri": jwksURI, "userinfo_endpoint": issuer + "/userinfo", "id_token_signing_alg_values_supported": []string{"RS256"},
			"token_endpoint_auth_methods_supported": []string{"client_secret_basic"},
		})
		return
	}

	switch r.URL.Path {
	case "/authorize":
		f.serveAuthorize(w, r)
	case "/token":
		f.serveToken(w, r, issuer)
	case "/redirect-target":
		f.mu.Lock()
		f.redirectedRequests++
		f.mu.Unlock()
		http.NotFound(w, r)
	case "/keys":
		encode := base64.RawURLEncoding.EncodeToString
		writeFixtureJSON(w, map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "alg": "RS256", "kid": "oidc-fixture-key", "use": "sig",
			"n": encode(f.key.N.Bytes()), "e": encode(big.NewInt(int64(f.key.E)).Bytes()),
		}}})
	case "/userinfo":
		if r.Header.Get("Authorization") != "Bearer synthetic-access-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		claims := map[string]any{"sub": fixtureSubject, "name": "Fixture Operator"}
		maps.Copy(claims, f.userInfo)
		writeFixtureJSON(w, claims)
	default:
		http.NotFound(w, r)
	}
}

func (f *oidcFixture) serveAuthorize(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if query.Get("response_type") != "code" || query.Get("client_id") != fixtureClientID ||
		query.Get("scope") != "openid profile email" || query.Get("redirect_uri") != fixtureRedirect ||
		query.Get("code_challenge_method") != "S256" || query.Get("state") == "" || query.Get("nonce") == "" {
		http.Error(w, "unexpected authorization request", http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	f.authorizations++
	code := fmt.Sprintf("synthetic-code-%d", f.authorizations)
	f.grants[code] = fixtureGrant{nonce: query.Get("nonce"), codeChallenge: query.Get("code_challenge")}
	f.mu.Unlock()
	params := url.Values{"code": {code}, "state": {query.Get("state")}}
	http.Redirect(w, r, fixtureRedirect+"?"+params.Encode(), http.StatusFound)
}

func (f *oidcFixture) serveToken(w http.ResponseWriter, r *http.Request, issuer string) {
	clientID, clientSecret, ok := r.BasicAuth()
	if !ok || clientID != fixtureClientID || clientSecret != fixtureSecret || r.FormValue("redirect_uri") != fixtureRedirect {
		http.Error(w, "unexpected token request", http.StatusUnauthorized)
		return
	}
	code := r.FormValue("code")
	f.mu.Lock()
	f.tokenRequests++
	grant, found := f.grants[code]
	delete(f.grants, code)
	f.mu.Unlock()
	if !found || grant.codeChallenge != fixtureCodeChallenge(r.FormValue("code_verifier")) {
		http.Error(w, "unexpected authorization code or PKCE verifier", http.StatusBadRequest)
		return
	}
	claims := map[string]any{
		"sub": fixtureSubject, "email": fixtureEmail, "iss": issuer, "aud": fixtureClientID, "nonce": grant.nonce,
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
	}
	maps.Copy(claims, f.tokenClaims)
	jwt, err := f.signJWT(claims)
	if err != nil {
		http.Error(w, "signing failed", http.StatusInternalServerError)
		return
	}
	writeFixtureJSON(w, map[string]any{"access_token": "synthetic-access-token", "token_type": "Bearer", "id_token": jwt})
}

func (f *oidcFixture) signJWT(claims map[string]any) (string, error) {
	encoded := base64.RawURLEncoding.EncodeToString
	raw, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	content := encoded([]byte(`{"alg":"RS256","kid":"oidc-fixture-key","typ":"JWT"}`)) + "." + encoded(raw)
	digest := sha256.Sum256([]byte(content))
	signature, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, digest[:])
	return content + "." + encoded(signature), err
}

func (f *oidcFixture) authorize(t *testing.T, authorizeURL string) (string, string) {
	t.Helper()
	client := *f.server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Get(authorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	callback, err := response.Location()
	if response.StatusCode != http.StatusFound || err != nil {
		t.Fatalf("IdP authorization status=%d, redirect error=%v", response.StatusCode, err)
	}
	return callback.Query().Get("code"), callback.Query().Get("state")
}

func writeFixtureJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func fixtureCodeChallenge(verifier string) string {
	digest := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(digest[:])
}
