package service_account

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/application/usecase/iam"
	"github.com/macielcr7/vms-gateway/internal/config"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	roleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role"
	accountentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/service_account"
	sessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	authsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/session"
	rolerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/role"
	rolepermissionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/role_permission"
	accountrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/service_account"
	idempotencyrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/idempotency/key"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type accountAuth struct {
	authsessionrepo.Repository
}

func (accountAuth) VerifyAccessToken(string, time.Time) (sessionentity.Session, error) {
	return sessionentity.Session{SessionID: 1, UserID: 2, RoleID: 3, IsActive: true}, nil
}

func (a accountAuth) GetSession(context.Context, requestcontext.RequestContext, uint64) (sessionentity.Session, error) {
	return a.VerifyAccessToken("", time.Time{})
}

func (accountAuth) HasPermission(context.Context, requestcontext.RequestContext, uint64, string, time.Time) (bool, error) {
	return true, nil
}

type delegatedRole struct {
	rolerepo.Repository
	assignable bool
}

func (r *delegatedRole) GetRole(_ context.Context, _ requestcontext.RequestContext, id uint64) (roleentity.Role, error) {
	return roleentity.Role{ID: id, Status: iamstatus.EntityStatusActive, DelegatedAssignable: r.assignable}, nil
}

type delegatedPermissions struct {
	rolepermissionrepo.Repository
}

func (delegatedPermissions) ListPermissionsForRole(context.Context, requestcontext.RequestContext, uint64) (map[string]struct{}, error) {
	return map[string]struct{}{"service_accounts.write": {}}, nil
}

type testAccounts struct {
	accountrepo.Repository
	current      accountentity.ServiceAccount
	mutations    int
	issuedSecret string
	idempotency  *accountIdempotency
}

func (a *testAccounts) GetServiceAccount(context.Context, requestcontext.RequestContext, uint64) (accountentity.ServiceAccount, error) {
	if a.current.ID == 0 {
		return accountentity.ServiceAccount{}, interfaces.ErrNotFound
	}
	return a.current, nil
}

func (a *testAccounts) CreateServiceAccount(ctx context.Context, _ requestcontext.RequestContext, in accountentity.ServiceAccount, secret string) (accountentity.ServiceAccount, error) {
	if err := a.idempotency.commitSecretReceipt(ctx, http.StatusCreated); err != nil {
		return accountentity.ServiceAccount{}, err
	}
	a.mutations++
	in.ID = 27
	a.current = in
	a.issuedSecret = secret
	return a.current, nil
}

func (a *testAccounts) RotateServiceAccountSecret(ctx context.Context, _ requestcontext.RequestContext, _ uint64, secret string) (accountentity.ServiceAccount, error) {
	if err := a.idempotency.commitSecretReceipt(ctx, http.StatusOK); err != nil {
		return accountentity.ServiceAccount{}, err
	}
	a.mutations++
	a.issuedSecret = secret
	return a.current, nil
}

func (a *testAccounts) DeleteServiceAccount(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	a.mutations++
	a.current = accountentity.ServiceAccount{}
	return true, nil
}

type accountIdempotency struct {
	idempotencyrepo.Repository
	envelope      map[string]any
	started       idempotencyrepo.Execution
	completeCalls int
}

func (a *accountIdempotency) AcquireIdempotencyKey(context.Context, requestcontext.RequestContext, string, string, string, uint32) (idempotencyrepo.AcquireStatus, map[string]any, error) {
	if a.envelope == nil {
		return idempotencyrepo.AcquireStatusAcquired, nil, nil
	}
	return idempotencyrepo.AcquireStatusAlreadyCompleted, a.envelope, nil
}

func (a *accountIdempotency) BeginIdempotencyExecution(_ context.Context, rctx requestcontext.RequestContext, scope, key string) error {
	a.started = idempotencyrepo.Execution{Scope: scope, Key: key, OwnerToken: rctx.RequestID}
	return nil
}

func (a *accountIdempotency) CompleteIdempotencyKey(_ context.Context, _ requestcontext.RequestContext, _, _ string, envelope map[string]any, _ bool) error {
	a.completeCalls++
	a.envelope = envelope
	return nil
}

func (a *accountIdempotency) commitSecretReceipt(ctx context.Context, status int) error {
	execution, ok := idempotencyrepo.ExecutionFromContext(ctx)
	if !ok || execution != a.started || execution.OwnerToken == "" {
		return interfaces.ErrConflict
	}
	a.envelope = map[string]any{
		"__http_status": float64(status), "__http_body_empty": true, idempotencyrepo.ServiceAccountSecretIssued: true,
	}
	return nil
}

func newAccountTestRouter(accounts *testAccounts, role *delegatedRole, idempotency *accountIdempotency) *gin.Engine {
	accounts.idempotency = idempotency
	auth := accountAuth{}
	ctx := shared.NewContext(config.Config{IdempotencyTTLSeconds: 60}, shared.Dependencies{
		TokenVerifier: auth,
		AuthSessions:  auth,
		Idempotency:   idempotency,
		RBAC:          auth,
		IamUC: iam.Usecase{
			ServiceAccounts: accounts,
			Roles:           role,
			RolePermissions: delegatedPermissions{},
		},
	})
	handler := New(ctx)
	router := gin.New()
	router.POST("/accounts", handler.PostV1DatabaseServiceAccounts)
	router.POST("/accounts/:id/rotate-secret", func(c *gin.Context) {
		handler.PostV1DatabaseServiceAccountsIdRotateSecret(c, 27)
	})
	router.DELETE("/accounts/:id", func(c *gin.Context) {
		handler.DeleteV1DatabaseServiceAccountsId(c, 27)
	})
	return router
}

func performAccountRequest(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Idempotency-Key", "request-1")
	req.Header.Set("Authorization", "Bearer unit-test")
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	return res
}

func TestAccountSecretIsIssuedOnceAndNeverStoredInReplayEnvelope(t *testing.T) {
	for _, tc := range []struct {
		name   string
		path   string
		body   string
		status int
	}{
		{"create", "/accounts", `{"name":"sample-account","role_id":8}`, http.StatusCreated},
		{"rotate", "/accounts/27/rotate-secret", "", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accounts := &testAccounts{current: accountentity.ServiceAccount{ID: 27, RoleID: 8}}
			role := &delegatedRole{assignable: true}
			idempotency := &accountIdempotency{}
			router := newAccountTestRouter(accounts, role, idempotency)

			first := performAccountRequest(router, http.MethodPost, tc.path, tc.body)
			var created openapi.ServiceAccountSecretResponse
			err := json.Unmarshal(first.Body.Bytes(), &created)
			if first.Code != tc.status || err != nil || created.ClientSecret == "" || created.ClientSecret != accounts.issuedSecret || accounts.mutations != 1 {
				t.Fatalf("initial status=%d mutations=%d decode error=%v", first.Code, accounts.mutations, err)
			}
			stored, err := json.Marshal(idempotency.envelope)
			if err != nil || len(idempotency.envelope) != 3 || idempotency.completeCalls != 0 || idempotency.envelope[idempotencyrepo.ServiceAccountSecretIssued] != true || strings.Contains(string(stored), created.ClientSecret) || strings.Contains(string(stored), "client_secret") {
				t.Fatalf("expected a transactional status-only receipt, separate completions=%d, marshal error=%v", idempotency.completeCalls, err)
			}

			replay := performAccountRequest(router, http.MethodPost, tc.path, tc.body)
			if replay.Code != http.StatusConflict || !strings.Contains(replay.Body.String(), "secret_already_issued") || strings.Contains(replay.Body.String(), created.ClientSecret) || accounts.mutations != 1 {
				t.Fatalf("replay status=%d mutations=%d", replay.Code, accounts.mutations)
			}

			role.assignable = false
			revoked := performAccountRequest(router, http.MethodPost, tc.path, tc.body)
			if revoked.Code != http.StatusForbidden || strings.Contains(revoked.Body.String(), created.ClientSecret) || accounts.mutations != 1 {
				t.Fatalf("revoked replay status=%d mutations=%d", revoked.Code, accounts.mutations)
			}
		})
	}
}

func TestAccountDeleteReplaysEmptySuccessAfterDeletion(t *testing.T) {
	accounts := &testAccounts{current: accountentity.ServiceAccount{ID: 27, RoleID: 8}}
	idempotency := &accountIdempotency{}
	router := newAccountTestRouter(accounts, &delegatedRole{assignable: true}, idempotency)
	for attempt := 1; attempt <= 2; attempt++ {
		res := performAccountRequest(router, http.MethodDelete, "/accounts/27", "")
		if res.Code != http.StatusNoContent || res.Body.Len() != 0 || accounts.mutations != 1 {
			t.Fatalf("attempt %d status=%d mutations=%d body=%s", attempt, res.Code, accounts.mutations, res.Body.String())
		}
	}
}
