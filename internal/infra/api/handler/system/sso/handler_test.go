package sso_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	iam "github.com/macielcr7/vms-gateway/internal/application/usecase/iam"
	system "github.com/macielcr7/vms-gateway/internal/application/usecase/system"
	"github.com/macielcr7/vms-gateway/internal/config"
	rc "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	external "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/external_identity"
	provider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	role "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role"
	session "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	status "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	user "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	activity "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	sessions "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/session"
	bindings "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/external_identity"
	providers "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/identity_provider"
	roles "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/role"
	permissions "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/role_permission"
	users "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/user"
	idempotency "github.com/macielcr7/vms-gateway/internal/domain/repository/idempotency/key"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

const (
	providersPath = "/v1/system/sso/identity-providers"
	bindingsPath  = "/v1/system/sso/external-identities"
	draft         = `{"provider_key":"corp","name":"Empresa","status":"inactive","issuer_url":"https://id.example.org","client_id":"vms","client_secret":"sample-secret","redirect_url":"https://admin.example.org/v1/auth/sso/corp/callback"}`
	link          = `{"provider_key":"corp","user_id":42,"external_subject":"PrivateSubject"}`
)

// Exercise generated routes, real authentication middleware, authorization, use cases and JSON.
type sessionStore = sessions.Repository
type userStore = users.Repository
type roleStore = roles.Repository
type permissionStore = permissions.Repository
type bindingStore = bindings.Repository
type logStore = activity.Repository

type fixture struct {
	sessionStore
	userStore
	roleStore
	permissionStore
	bindingStore
	logStore
	router                       http.Handler
	denied                       string
	provider                     provider.IdentityProvider
	write                        providers.UpsertInput
	checkErr                     error
	inactiveUser, restrictedRole bool
	binding                      bindings.UpsertInput
	logs                         []activity.CreateInput
	countFilter                  activity.ListFilter
	idempotency                  *providerIdempotency
	condominiumID                uint64
	delegatedCaller              bool
	providerWrites               int
}

type providerIdempotency struct {
	envelope map[string]any
}

func (p *providerIdempotency) AcquireIdempotencyKey(context.Context, rc.RequestContext, string, string, string, uint32) (idempotency.AcquireStatus, map[string]any, error) {
	if p.envelope != nil {
		return idempotency.AcquireStatusAlreadyCompleted, p.envelope, nil
	}
	return idempotency.AcquireStatusAcquired, nil, nil
}

func (*providerIdempotency) BeginIdempotencyExecution(context.Context, rc.RequestContext, string, string) error {
	return nil
}

func (p *providerIdempotency) CompleteIdempotencyKey(_ context.Context, _ rc.RequestContext, _, _ string, envelope map[string]any, _ bool) error {
	p.envelope = envelope
	return nil
}

func newFixture(bootstrap *interfaces.SSOProviderConfig) *fixture {
	gin.SetMode(gin.TestMode)
	f := &fixture{idempotency: &providerIdempotency{}}
	deps := shared.Dependencies{
		AuthSessions: f, TokenVerifier: f, RBAC: f, SSOBootstrapConfig: bootstrap,
		Idempotency: f.idempotency,
		IamUC: iam.Usecase{IdentityProviders: f, SSOChecker: f, SSOTests: f, ActivityLogs: f,
			SSOBootstrapConfig: bootstrap, Users: f, Roles: f, RolePermissions: f, ExternalIdentities: f},
		SystemUC: system.Usecase{ActivityLogs: f},
	}
	router := gin.New()
	openapi.RegisterHandlers(router, handler.New(config.Config{AuthSSOPublicOrigin: "https://admin.example.org"}, deps))
	f.router = router
	return f
}

func (f *fixture) request(t *testing.T, method, path, body string, want int) string {
	return f.requestWithIdempotencyKey(t, method, path, body, "", want)
}

func (f *fixture) requestWithIdempotencyKey(t *testing.T, method, path, body, key string, want int) string {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	if w.Code != want || !json.Valid(w.Body.Bytes()) || strings.Contains(w.Body.String(), "sample-secret") {
		t.Fatalf("%s %s: expected HTTP %d and safe JSON, got %d %s", method, path, want, w.Code, w.Body.String())
	}
	return w.Body.String()
}

func (f *fixture) VerifyAccessToken(string, time.Time) (session.Session, error) {
	return session.Session{SessionID: 7, UserID: 11, RoleID: 13, CondominiumID: f.condominiumID, IsActive: true, ExpiresAt: time.Now().Add(time.Minute)}, nil
}

func (f *fixture) GetSession(context.Context, rc.RequestContext, uint64) (session.Session, error) {
	return f.VerifyAccessToken("", time.Now())
}

func (f *fixture) HasPermission(_ context.Context, _ rc.RequestContext, _ uint64, permission string, _ time.Time) (bool, error) {
	return permission != f.denied, nil
}

func (f *fixture) GetIdentityProviderByProviderKey(_ context.Context, _ rc.RequestContext, key string) (provider.IdentityProvider, error) {
	if f.provider.ProviderKey != key {
		return provider.IdentityProvider{}, interfaces.ErrNotFound
	}
	return f.provider, nil
}

func (f *fixture) ListIdentityProviders(context.Context, rc.RequestContext) ([]provider.IdentityProvider, error) {
	if f.provider.ID == 0 {
		return nil, nil
	}
	return []provider.IdentityProvider{f.provider}, nil
}

func (f *fixture) UpsertIdentityProvider(_ context.Context, _ rc.RequestContext, in providers.UpsertInput) (provider.IdentityProvider, error) {
	f.providerWrites++
	f.write = in
	secret := f.provider.ClientSecret
	if in.ClientSecret != nil {
		secret = *in.ClientSecret
	}
	f.provider = provider.IdentityProvider{ID: 5, ProviderKey: in.ProviderKey, Type: in.Type, Name: in.Name, Status: in.Status,
		IssuerURL: in.IssuerURL, ClientID: in.ClientID, ClientSecret: secret, RedirectURL: in.RedirectURL, Scopes: in.Scopes,
		MetadataOnly: !in.CreateOnly && !in.UpdateOnly, AllowEmailLinking: in.AllowEmailLinking}
	return f.provider, nil
}

func (f *fixture) CheckConnection(ctx context.Context, cfg interfaces.SSOProviderConfig) error {
	if _, ok := ctx.Deadline(); !ok || cfg.IssuerURL != f.provider.IssuerURL {
		return errors.New("missing deadline or issuer")
	}
	return f.checkErr
}

func (f *fixture) RecordConnectionTest(_ context.Context, _ rc.RequestContext, _ string, at time.Time, success bool, message string) error {
	f.provider.LastTestAt, f.provider.LastTestSuccess, f.provider.LastTestMessage = at, success, message
	return nil
}

func (f *fixture) Create(_ context.Context, _ rc.RequestContext, in activity.CreateInput) (uint64, error) {
	f.logs = append(f.logs, in)
	return uint64(len(f.logs)), nil
}

func (f *fixture) CountActivityLogs(_ context.Context, _ rc.RequestContext, filter activity.ListFilter) (uint64, error) {
	f.countFilter = filter
	return 3, nil
}

func (f *fixture) GetUser(_ context.Context, _ rc.RequestContext, id uint64) (user.User, error) {
	item := user.User{ID: id, RoleID: 21, Status: status.EntityStatusActive}
	if f.inactiveUser {
		item.Status = status.EntityStatusInactive
	}
	return item, nil
}

func (f *fixture) ListPermissionsForRole(context.Context, rc.RequestContext, uint64) (map[string]struct{}, error) {
	permissions := map[string]struct{}{"sso.write": {}}
	if !f.delegatedCaller {
		permissions["access_control.write"] = struct{}{}
	}
	return permissions, nil
}

func (f *fixture) GetRole(_ context.Context, _ rc.RequestContext, id uint64) (role.Role, error) {
	if id == 13 {
		name := "admin"
		if f.delegatedCaller {
			name = "delegated_admin"
		}
		return role.Role{ID: id, Name: name, Status: status.EntityStatusActive, DelegatedAssignable: f.delegatedCaller}, nil
	}
	return role.Role{ID: id, Status: status.EntityStatusActive, DelegatedAssignable: !f.restrictedRole}, nil
}

func (f *fixture) UpsertExternalIdentity(_ context.Context, _ rc.RequestContext, in bindings.UpsertInput) (external.ExternalIdentity, error) {
	if f.binding.ExternalSubject != "" {
		return external.ExternalIdentity{}, interfaces.ErrConflict
	}
	f.binding = in
	return external.ExternalIdentity{ID: 63, UserID: in.UserID, IdentityProviderID: in.IdentityProviderID, ExternalSubject: in.ExternalSubject}, nil
}

func (f *fixture) ListExternalIdentities(_ context.Context, _ rc.RequestContext, p pagination.Pagination, filter bindings.ListFilter) ([]external.ExternalIdentity, pagination.Meta, error) {
	if !filter.DelegatedAssignableOnly || filter.Query != "eva" {
		return nil, pagination.Meta{}, interfaces.ErrInvalidArgument
	}
	return nil, pagination.Meta{Page: p.Page, PerPage: p.PerPage, Total: 8, UniqueUsers: 6}, nil
}

func assertContains(t *testing.T, body string, values ...string) {
	t.Helper()
	for _, v := range values {
		if !strings.Contains(body, v) {
			t.Fatalf("missing %q in %s", v, body)
		}
	}
}

func TestProviderAPIContract(t *testing.T) {
	f := newFixture(nil)
	f.request(t, "PATCH", providersPath+"/corp", draft, 404)
	body := f.request(t, "POST", providersPath, draft, 201)
	assertContains(t, body, `"source":"database"`, `"runtime_enabled":false`, `"has_client_secret":true`, `"allow_email_linking":false`, `"allowed_email_domains":[]`, `"required_claims":[]`, `"role_mappings":[]`, `"scopes":["openid","profile","email"]`)
	if !f.write.CreateOnly || f.write.UpdateOnly {
		t.Fatal("expected create-only")
	}
	f.request(t, "POST", providersPath, draft, 409)
	f.provider.Scopes = nil
	lowerBound := time.Now().Add(-24 * time.Hour)
	body = f.request(t, "GET", providersPath, "", 200)
	assertContains(t, body, `"scopes":[]`, `"allowed_email_domains":[]`, `"required_claims":[]`, `"role_mappings":[]`, `"denied_last_24h":3`)
	if f.countFilter.Action != "auth.sso.denied" || f.countFilter.CreatedSince.Before(lowerBound) || f.countFilter.CreatedSince.After(time.Now().Add(-24*time.Hour)) {
		t.Fatalf("wrong audit filter %+v", f.countFilter)
	}
	edit := strings.NewReplacer("inactive", "active", "sample-secret", "   ").Replace(draft)
	body = f.request(t, "PATCH", providersPath+"/corp", edit, 200)
	assertContains(t, body, `"runtime_enabled":true`, `"has_client_secret":true`, `"role_mappings":[]`, `"required_claims":[]`, `"allowed_email_domains":[]`)
	if !f.write.UpdateOnly || f.write.CreateOnly || f.write.ClientSecret != nil || len(f.logs) != 2 {
		t.Fatal("update did not preserve the secret or audit correctly")
	}
	f.denied = "auth_activity.read"
	f.countFilter = activity.ListFilter{}
	if strings.Contains(f.request(t, "GET", providersPath, "", 200), "denied_last_24h") || f.countFilter.Action != "" {
		t.Fatal("audit metric without permission")
	}
	f.denied = "sso.read"
	f.request(t, "GET", providersPath, "", 403)
	f.denied = "sso.write"
	f.request(t, "PATCH", providersPath+"/corp", edit, 403)
	f.request(t, "POST", providersPath+"/corp/test", "", 403)
}

func TestProviderAdministrationRequiresGlobalAdminScope(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*fixture)
	}{
		{name: "delegated admin", prepare: func(f *fixture) { f.delegatedCaller = true }},
		{name: "selected condominium from session", prepare: func(f *fixture) { f.condominiumID = 42 }},
		{name: "missing global admin permission", prepare: func(f *fixture) { f.denied = "access_control.write" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(nil)
			test.prepare(f)
			clientSelectedScope := strings.TrimSuffix(draft, "}") + `,"condominium_id":0}`
			f.request(t, "POST", providersPath, clientSelectedScope, http.StatusForbidden)
			f.request(t, "PATCH", providersPath+"/corp", draft, http.StatusForbidden)
			f.request(t, "POST", providersPath+"/corp/test", "", http.StatusForbidden)
			if f.providerWrites != 0 || f.provider.ID != 0 || f.provider.LastTestAt != (time.Time{}) {
				t.Fatal("provider operation reached storage or the connection checker")
			}
		})
	}
}

func TestProviderIdempotencyReplayRechecksGlobalAdminScope(t *testing.T) {
	f := newFixture(nil)
	f.requestWithIdempotencyKey(t, "POST", providersPath, draft, "provider-create-key", http.StatusCreated)
	if f.providerWrites != 1 || f.idempotency.envelope == nil {
		t.Fatal("expected the authorized request to be stored")
	}

	f.delegatedCaller = true
	f.requestWithIdempotencyKey(t, "POST", providersPath, draft, "provider-create-key", http.StatusForbidden)
	if f.providerWrites != 1 {
		t.Fatal("idempotent replay returned a cached provider result to a delegated admin")
	}
}

func TestInvalidPoliciesNeverReachStorage(t *testing.T) {
	for name, input := range map[string]string{
		"secret":          strings.Replace(draft, "sample-secret", " ", 1),
		"issuer":          strings.Replace(draft, "https://id", "http://id", 1),
		"issuer port":     strings.Replace(draft, "id.example.org", "id.example.org:65536", 1),
		"issuer wildcard": strings.Replace(draft, "id.example.org", "*.example.org", 1),
		"callback host":   strings.Replace(draft, "admin.example.org", "other.example.org", 1),
		"callback path":   strings.Replace(draft, "corp/callback", "other/callback", 1),
		"callback query":  strings.Replace(draft, "corp/callback", "corp/callback?q=1", 1),
		"scope":           draft[:len(draft)-1] + `,"scopes":["profile"]}`,
		"domain":          draft[:len(draft)-1] + `,"allow_email_linking":true,"allowed_email_domains":[]}`,
		"wildcard":        draft[:len(draft)-1] + `,"allowed_email_domains":["*.example.org"]}`,
		"claim":           draft[:len(draft)-1] + `,"required_claims":[{"claim_key":"tenant","allowed_values":["acme",""]}]}`,
		"mapping":         draft[:len(draft)-1] + `,"role_claim_key":"groups","role_mappings":[{"claim_value":"a","role_id":0}]}`,
		"conflict":        draft[:len(draft)-1] + `,"role_claim_key":"groups","role_mappings":[{"claim_value":"a","role_id":2},{"claim_value":"A","role_id":3}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(nil)
			f.request(t, "POST", providersPath, input, 400)
			if f.provider.ID != 0 || len(f.logs) != 0 {
				t.Fatal("invalid configuration was saved")
			}
		})
	}
}

func TestGlobalAdminCanAssignRestrictedRoles(t *testing.T) {
	for _, policy := range []string{
		`,"default_role_id":21}`,
		`,"role_claim_key":"groups","role_mappings":[{"claim_value":"admin","role_id":21}]}`,
	} {
		f := newFixture(nil)
		request := strings.TrimSuffix(draft, "}") + policy
		f.restrictedRole = true
		f.request(t, "POST", providersPath, request, 201)
		if f.provider.ID == 0 || len(f.logs) != 1 {
			t.Fatal("global administrator could not assign a restricted role")
		}
		f.request(t, "PATCH", providersPath+"/corp", request, 200)
		if len(f.logs) != 2 {
			t.Fatal("provider edit was not audited")
		}
	}
}

func TestDiscoveryRecordsSanitizedResultEvenForDraft(t *testing.T) {
	f := newFixture(nil)
	f.request(t, "POST", providersPath, draft, 201)
	assertContains(t, f.request(t, "POST", providersPath+"/corp/test", "", 200), `"success":true`, `"tested_at":`)
	f.checkErr = errors.New("remote response with sample-secret")
	assertContains(t, f.request(t, "POST", providersPath+"/corp/test", "", 200), `"success":false`)
	assertContains(t, f.request(t, "GET", providersPath, "", 200), `"last_test_success":false`, `"last_test_at":`, `"runtime_enabled":false`)
	if len(f.logs) != 3 || f.logs[2].Action != "iam.identity_provider.tested" || strings.Contains(f.logs[2].DetailsJSON, "sample-secret") {
		t.Fatal("invalid audit")
	}
}

func TestManualBindingEnforcesPermissionsAndScope(t *testing.T) {
	f := newFixture(nil)
	f.request(t, "POST", providersPath, draft, 201)
	f.denied = "users.read"
	f.request(t, "POST", bindingsPath, link, 403)
	f.request(t, "POST", bindingsPath+"/42/rebind", `{"user_id":42}`, 403)
	f.denied = "sso.write"
	f.request(t, "POST", bindingsPath, link, 403)
	f.denied = ""
	f.inactiveUser = true
	f.request(t, "POST", bindingsPath, link, 400)
	f.inactiveUser = false
	f.delegatedCaller = true
	f.restrictedRole = true
	f.request(t, "POST", bindingsPath, link, 403)
	f.restrictedRole = false
	f.request(t, "POST", bindingsPath, strings.Replace(link, "PrivateSubject", " ", 1), 400)
	body := f.request(t, "POST", bindingsPath, link, 201)
	if !f.binding.CreateOnly || f.binding.ExpectedIssuer != f.provider.IssuerURL || f.binding.UserID != 42 || strings.Contains(body, "last_login_at") {
		t.Fatal("invalid initial binding")
	}
	if len(f.logs) != 2 || f.logs[1].Action != "iam.external_identity.created" || strings.Contains(f.logs[1].DetailsJSON, "PrivateSubject") {
		t.Fatal("invalid audit")
	}
	f.request(t, "POST", bindingsPath, link, 409)
	assertContains(t, f.request(t, "GET", bindingsPath+"?q=eva&page=2&per_page=2", "", 200), `"unique_users":6`, `"total":8`, `"page":2`)
}

func TestManualBindingPreservesExactSubject(t *testing.T) {
	f := newFixture(nil)
	f.request(t, "POST", providersPath, draft, 201)
	subject := " " + strings.Repeat("A", 253) + " "
	f.request(t, "POST", bindingsPath, strings.Replace(link, "PrivateSubject", subject+"x", 1), 400)
	f.request(t, "POST", bindingsPath, strings.Replace(link, "PrivateSubject", subject, 1), 201)
	if f.binding.ExternalSubject != subject {
		t.Fatal("subject was altered")
	}
}

func TestManualBindingForEnvironmentHasNoStoredSecret(t *testing.T) {
	f := newFixture(&interfaces.SSOProviderConfig{ID: "corp", Name: "Corp", Type: "oidc", IssuerURL: "https://id.example.org", ClientID: "vms", ClientSecret: "sample-secret", RedirectURL: "https://admin.example.org/v1/auth/sso/corp/callback"})
	f.request(t, "POST", providersPath, draft, 409)
	assertContains(t, f.request(t, "GET", bindingsPath+"?provider_key=corp", "", 200), `"items":[]`, `"unique_users":0`)
	f.request(t, "POST", bindingsPath, link, 201)
	if f.write.ClientSecret != nil || f.provider.ClientID != "" || !f.provider.MetadataOnly {
		t.Fatal("environment credentials persisted")
	}
	assertContains(t, f.request(t, "GET", providersPath, "", 200), `"source":"environment"`, `"runtime_enabled":true`, `"allow_email_linking":false`)
	f.request(t, "PATCH", providersPath+"/corp", draft, 409)
	f.provider.Status = status.EntityStatusInactive
	assertContains(t, f.request(t, "GET", providersPath, "", 200), `"runtime_enabled":false`)
	f.request(t, "POST", bindingsPath, link, 409)
}
