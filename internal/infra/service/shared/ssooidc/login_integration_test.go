package ssooidc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	authuc "github.com/macielcr7/vms-gateway/internal/application/usecase/auth"
	iamuc "github.com/macielcr7/vms-gateway/internal/application/usecase/iam"
	"github.com/macielcr7/vms-gateway/internal/config"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	authuser "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/auth_user"
	externalidentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/external_identity"
	identityprovider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	iamuser "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	sessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/session"
	externalidentityrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/external_identity"
	identityproviderrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/identity_provider"
	userrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/user"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	authhandler "github.com/macielcr7/vms-gateway/internal/infra/api/handler/auth"
	handlershared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
	"github.com/macielcr7/vms-gateway/internal/infra/service/shared/authjwt"
)

type fixtureAudit struct {
	activitylogrepo.Repository
	entries []activitylogrepo.CreateInput
}

func (a *fixtureAudit) Create(_ context.Context, _ requestcontext.RequestContext, entry activitylogrepo.CreateInput) (uint64, error) {
	a.entries = append(a.entries, entry)
	return uint64(len(a.entries)), nil
}

func TestOIDCLoginContinuesAfterMetadataCreationAndRestart(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fixture := newOIDCFixture(t, map[string]any{"email_verified": true}, nil)
	providers := &fixtureProviders{}
	identities := &fixtureIdentities{}
	users := &fixtureUsers{user: iamuser.User{ID: 9, RoleID: 7, Status: iamstatus.EntityStatusActive, Email: fixtureEmail}}
	sessions := &fixtureSessions{}
	audit := &fixtureAudit{}
	bootstrap := &interfaces.SSOProviderConfig{
		ID: "corporate", Name: "Corporate SSO", Type: "oidc", IssuerURL: fixture.server.URL,
		ClientID: fixtureClientID, ClientSecret: fixtureSecret, RedirectURL: fixtureRedirect, AllowedEmailDomains: []string{"company.test"},
	}
	cfg := config.Config{
		JwtSecret: "fixture-local-session-signing-secret", AuthCookieSecure: true, AuthSSOStateTTLSeconds: 120,
		AuthSSOStateCookieName: "state_cookie", AuthAccessCookieName: "access_cookie", AuthRefreshCookieName: "refresh_cookie",
		AccessTokenTTLSeconds: 600, RefreshTokenTTLSeconds: 3600,
	}
	signer := authjwt.HS256Service{Secret: []byte(cfg.JwtSecret)}
	newRouter := func() *gin.Engine {
		return newFixtureSSORouter(cfg, handlershared.Dependencies{
			SSOBootstrapConfig: bootstrap,
			SSOProviderFactory: &fixtureOIDCFactory{
				registry: NewRegistry(strings.TrimPrefix(fixture.server.URL, "https://")), fixture: fixture,
				trusted: make(map[*Provider]struct{}),
			},
			IamUC: iamuc.Usecase{IdentityProviders: providers},
			AuthUC: authuc.Usecase{
				ActivityLogs:      audit,
				IdentityProviders: providers, ExternalIdentities: identities, SSOBootstrapConfig: bootstrap,
				Users: users, AuthUsers: users, Sessions: sessions, TokenSigner: signer, AccessTTL: time.Minute, RefreshTTL: time.Hour,
			},
		})
	}

	start := func(router *gin.Engine) (*http.Cookie, string, string) {
		t.Helper()
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "https://admin.example.test/v1/auth/sso/corporate/start?return_to=%2Fdashboard", nil))
		location := recorder.Header().Get("Location")
		cookies := recorder.Result().Cookies()
		if recorder.Code != http.StatusFound || !strings.HasPrefix(location, fixture.server.URL+"/authorize?") ||
			len(cookies) != 1 || cookies[0].Name != cfg.AuthSSOStateCookieName || !cookies[0].HttpOnly || !cookies[0].Secure {
			t.Fatalf("start response %d, location %q, cookies %v", recorder.Code, location, cookies)
		}
		code, state := fixture.authorize(t, location)
		return cookies[0], code, state
	}
	callback := func(router *gin.Engine, cookie *http.Cookie, code, state string) *httptest.ResponseRecorder {
		t.Helper()
		params := url.Values{"code": {code}, "state": {state}}
		req := httptest.NewRequest(http.MethodGet, fixtureRedirect+"?"+params.Encode(), nil)
		req.AddCookie(cookie)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		return recorder
	}
	assertListed := func(router *gin.Engine, expected int) {
		t.Helper()
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "https://admin.example.test/v1/auth/sso/providers", nil))
		var response openapi.AuthSsoProviderListResponse
		err := json.Unmarshal(recorder.Body.Bytes(), &response)
		if recorder.Code != http.StatusOK || err != nil || len(response.Items) != expected || expected > 0 && response.Items[0].Id != "corporate" {
			t.Fatalf("public list response status=%d, body=%s", recorder.Code, recorder.Body.String())
		}
	}
	assertSession := func(response *httptest.ResponseRecorder, status int) {
		t.Helper()
		if response.Code != status {
			t.Fatalf("session response status=%d, expected=%d, body=%s", response.Code, status, response.Body.String())
		}
		foundAccess, foundRefresh := false, false
		for _, cookie := range response.Result().Cookies() {
			switch cookie.Name {
			case cfg.AuthAccessCookieName:
				verified, err := signer.VerifyAccessToken(cookie.Value, time.Now())
				foundAccess = cookie.Secure && cookie.HttpOnly && err == nil && verified.UserID == 9 && verified.RoleID == 7
			case cfg.AuthRefreshCookieName:
				foundRefresh = cookie.Secure && cookie.HttpOnly && cookie.Value != ""
			}
		}
		if !foundAccess || !foundRefresh {
			t.Fatal("expected valid HttpOnly session cookies for the linked local user")
		}
	}

	router := newRouter()
	assertListed(router, 1)
	for range 2 {
		cookie, code, state := start(router)
		resp := callback(router, cookie, code, state)
		assertSession(resp, http.StatusFound)
		if resp.Header().Get("Location") != "/dashboard" {
			t.Fatalf("callback redirect: %s", resp.Header().Get("Location"))
		}
		if !providers.item.MetadataOnly || providers.item.ClientSecret != "" || identities.item.UserID != 9 {
			t.Fatal("first-login provider record or external binding was not preserved")
		}
		assertListed(router, 1)
		router = newRouter()
	}
	if sessions.created != 2 || users.emailQueries != 1 || identities.writes != 2 {
		t.Fatalf("sessions=%d, account searches=%d, binding writes=%d", sessions.created, users.emailQueries, identities.writes)
	}

	denialCookie, _, denialState := start(router)
	entries := len(audit.entries)
	for _, test := range []struct{ state, target string }{
		{"invalid", "invalid_state"}, {denialState, "access_denied"},
	} {
		denial := httptest.NewRequest(http.MethodGet, fixtureRedirect+"?error=access_denied&error_description=private&state="+url.QueryEscape(test.state), nil)
		denial.AddCookie(denialCookie)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, denial)
		if w.Header().Get("Location") != "/login?sso_error="+test.target {
			t.Fatalf("unexpected denial redirect %s", w.Header().Get("Location"))
		}
	}
	if len(audit.entries) != entries+1 || audit.entries[entries].Action != "auth.sso.denied" ||
		!strings.Contains(audit.entries[entries].DetailsJSON, "provider_access_denied") ||
		strings.Contains(audit.entries[entries].DetailsJSON, "private") {
		t.Fatal("expected one sanitized denial after a valid state")
	}

	cookie, code, state := start(router)
	providers.item.Status = iamstatus.EntityStatusInactive
	resp := callback(router, cookie, code, state)
	if resp.Code != http.StatusFound || resp.Header().Get("Location") != "/login?sso_error=not_configured" || sessions.created != 2 {
		t.Fatalf("inactive provider callback status=%d location=%q sessions=%d", resp.Code, resp.Header().Get("Location"), sessions.created)
	}
	assertListed(router, 0)
	fixture.mu.Lock()
	requests := fixture.tokenRequests
	fixture.mu.Unlock()
	if requests != 2 {
		t.Fatalf("expected no token request for inactive provider, total=%d", requests)
	}

	local := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "https://admin.example.test/v1/auth/login", strings.NewReader(`{"username":"fixture-operator","password":"fixture-password"}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(local, request)
	assertSession(local, http.StatusOK)
}

func newFixtureSSORouter(cfg config.Config, deps handlershared.Dependencies) *gin.Engine {
	server := gin.New()
	handler := authhandler.New(handlershared.NewContext(cfg, deps))
	server.GET("/v1/auth/sso/providers", handler.GetV1AuthSsoProviders)
	server.GET("/v1/auth/sso/:provider/start", func(c *gin.Context) {
		returnTo := c.Query("return_to")
		handler.GetV1AuthSsoProviderIdStart(c, c.Param("provider"), openapi.GetV1AuthSsoProviderIdStartParams{ReturnTo: &returnTo})
	})
	server.GET("/v1/auth/sso/:provider/callback", func(c *gin.Context) {
		code, state, providerError := c.Query("code"), c.Query("state"), c.Query("error")
		handler.GetV1AuthSsoProviderIdCallback(c, c.Param("provider"), openapi.GetV1AuthSsoProviderIdCallbackParams{Code: &code, State: &state, Error: &providerError})
	})
	server.POST("/v1/auth/login", handler.PostV1AuthLogin)
	return server
}

type fixtureOIDCFactory struct {
	registry *Registry
	fixture  *oidcFixture
	trusted  map[*Provider]struct{}
}

func (f *fixtureOIDCFactory) Build(config interfaces.SSOProviderConfig) interfaces.SSOProvider {
	provider := f.registry.Build(config).(*Provider)
	if _, ok := f.trusted[provider]; !ok {
		f.fixture.trustTestCertificate(provider)
		f.trusted[provider] = struct{}{}
	}
	return provider
}

type fixtureProviders struct {
	item identityprovider.IdentityProvider
}

func (f *fixtureProviders) GetIdentityProviderByProviderKey(_ context.Context, _ requestcontext.RequestContext, key string) (identityprovider.IdentityProvider, error) {
	if f.item.ID == 0 || f.item.ProviderKey != key {
		return identityprovider.IdentityProvider{}, interfaces.ErrNotFound
	}
	return f.item, nil
}

func (f *fixtureProviders) ListIdentityProviders(context.Context, requestcontext.RequestContext) ([]identityprovider.IdentityProvider, error) {
	if f.item.ID == 0 {
		return nil, nil
	}
	return []identityprovider.IdentityProvider{f.item}, nil
}

func (f *fixtureProviders) UpsertIdentityProvider(_ context.Context, _ requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (identityprovider.IdentityProvider, error) {
	if f.item.ID == 0 {
		f.item = identityprovider.IdentityProvider{
			ID: 1, ProviderKey: in.ProviderKey, Name: in.Name, Type: in.Type, IssuerURL: in.IssuerURL, MetadataOnly: true,
			Status: in.Status, AllowEmailLinking: in.AllowEmailLinking,
		}
	}
	if f.item.IssuerURL != in.IssuerURL || f.item.Status != iamstatus.EntityStatusActive {
		return identityprovider.IdentityProvider{}, interfaces.ErrConflict
	}
	return f.item, nil
}

type fixtureIdentities struct {
	externalidentityrepo.Repository
	item   externalidentity.ExternalIdentity
	writes int
}

func (f *fixtureIdentities) GetExternalIdentityByProviderSubject(_ context.Context, _ requestcontext.RequestContext, id uint64, subject string) (externalidentity.ExternalIdentity, error) {
	if f.item.ID == 0 || f.item.IdentityProviderID != id || f.item.ExternalSubject != subject {
		return externalidentity.ExternalIdentity{}, interfaces.ErrNotFound
	}
	return f.item, nil
}

func (f *fixtureIdentities) GetExternalIdentityByProviderUser(_ context.Context, _ requestcontext.RequestContext, id, userID uint64) (externalidentity.ExternalIdentity, error) {
	if f.item.ID == 0 || f.item.IdentityProviderID != id || f.item.UserID != userID {
		return externalidentity.ExternalIdentity{}, interfaces.ErrNotFound
	}
	return f.item, nil
}

func (f *fixtureIdentities) UpsertExternalIdentity(_ context.Context, _ requestcontext.RequestContext, in externalidentityrepo.UpsertInput) (externalidentity.ExternalIdentity, error) {
	if in.ExpectedIssuer == "" || f.item.ID != 0 && (f.item.ExternalSubject != in.ExternalSubject || f.item.UserID != in.UserID) {
		return externalidentity.ExternalIdentity{}, interfaces.ErrConflict
	}
	f.writes++
	f.item = externalidentity.ExternalIdentity{ID: 1, IdentityProviderID: in.IdentityProviderID, UserID: in.UserID, ExternalSubject: in.ExternalSubject}
	return f.item, nil
}

type fixtureUsers struct {
	userrepo.Repository
	user         iamuser.User
	emailQueries int
}

func (f *fixtureUsers) GetUser(_ context.Context, _ requestcontext.RequestContext, userID uint64) (iamuser.User, error) {
	if userID != f.user.ID {
		return iamuser.User{}, interfaces.ErrNotFound
	}
	return f.user, nil
}

func (f *fixtureUsers) ListUsers(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, _ uint64, status iamstatus.EntityStatus, _ bool) ([]iamuser.User, pagination.Meta, error) {
	f.emailQueries++
	if p.Query == f.user.Email && status == f.user.Status {
		return []iamuser.User{f.user}, pagination.Meta{Total: 1}, nil
	}
	return nil, pagination.Meta{}, nil
}

func (f *fixtureUsers) AuthenticateUser(_ context.Context, _ requestcontext.RequestContext, username, password string) (authuser.AuthUser, error) {
	if username != "fixture-operator" || password != "fixture-password" {
		return authuser.AuthUser{}, interfaces.ErrUnauthorized
	}
	return authuser.AuthUser{UserID: f.user.ID, RoleID: f.user.RoleID}, nil
}

type fixtureSessions struct {
	sessionrepo.RefreshRepository
	created uint64
}

func (f *fixtureSessions) CreateSession(_ context.Context, _ requestcontext.RequestContext, _ uint64, _ uint64, _ string, _ time.Time, _, _ string) (uint64, error) {
	f.created++
	return f.created, nil
}
