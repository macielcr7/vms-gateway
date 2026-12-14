package role

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/config"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	sessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type tokenVerifierStub struct{}

func (tokenVerifierStub) VerifyAccessToken(string, time.Time) (sessionentity.Session, error) {
	return sessionentity.Session{
		SessionID: 7,
		UserID:    11,
		RoleID:    13,
		IsActive:  true,
		ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
	}, nil
}

type sessionRepoStub struct{}

func (sessionRepoStub) CreateSession(context.Context, requestcontext.RequestContext, uint64, uint64, string, time.Time, string, string) (uint64, error) {
	return 0, nil
}
func (sessionRepoStub) GetSession(context.Context, requestcontext.RequestContext, uint64) (sessionentity.Session, error) {
	return sessionentity.Session{
		SessionID: 7,
		UserID:    11,
		RoleID:    13,
		IsActive:  true,
		ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
	}, nil
}
func (sessionRepoStub) GetSessionByRefreshTokenHash(context.Context, requestcontext.RequestContext, string) (sessionentity.Session, error) {
	return sessionentity.Session{}, nil
}
func (sessionRepoStub) RotateSessionRefreshToken(context.Context, requestcontext.RequestContext, uint64, string, time.Time) error {
	return nil
}
func (sessionRepoStub) LogoutSession(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	return false, nil
}
func (sessionRepoStub) LogoutUserSessions(context.Context, requestcontext.RequestContext, uint64) (uint64, error) {
	return 0, nil
}

type captureRBAC struct {
	seen []string
}

func (r *captureRBAC) HasPermission(_ context.Context, _ requestcontext.RequestContext, _ uint64, permission string, _ time.Time) (bool, error) {
	r.seen = append(r.seen, permission)
	return false, nil
}

func newHandlerContext(rbac middleware.RBACChecker) *shared.Context {
	deps := shared.Dependencies{
		TokenVerifier: tokenVerifierStub{},
		AuthSessions:  sessionRepoStub{},
		RBAC:          rbac,
	}

	return &shared.Context{
		Cfg:  config.Config{},
		Deps: deps,
		Mw:   middleware.New(config.Config{}, deps.TokenVerifier, deps.AuthSessions, deps.RBAC, nil, nil, nil, nil),
	}
}

func newAuthRequest(method, target string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	req.Header.Set("Authorization", "Bearer test-token")
	return req
}

func TestHandler_UsesAccessControlPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		method     string
		target     string
		expected   []string
		invokeFunc func(Handler, *gin.Context)
	}{
		{
			name:   "list roles uses access_control.read",
			method: http.MethodGet,
			target: "/v1/database/roles",
			expected: []string{
				"access_control.read",
				"users.read",
				"users.write",
				"service_accounts.read",
				"service_accounts.write",
				"sso.read",
				"sso.write",
			},
			invokeFunc: func(h Handler, c *gin.Context) {
				h.GetV1DatabaseRoles(c, openapi.GetV1DatabaseRolesParams{})
			},
		},
		{
			name:     "create role uses access_control.write",
			method:   http.MethodPost,
			target:   "/v1/database/roles",
			expected: []string{"access_control.write"},
			invokeFunc: func(h Handler, c *gin.Context) {
				h.PostV1DatabaseRoles(c)
			},
		},
		{
			name:     "delete role uses access_control.delete",
			method:   http.MethodDelete,
			target:   "/v1/database/roles/1",
			expected: []string{"access_control.delete"},
			invokeFunc: func(h Handler, c *gin.Context) {
				h.DeleteV1DatabaseRolesId(c, 1)
			},
		},
		{
			name:   "get role uses access_control.read",
			method: http.MethodGet,
			target: "/v1/database/roles/1",
			expected: []string{
				"access_control.read",
				"users.read",
				"users.write",
				"service_accounts.read",
				"service_accounts.write",
				"sso.read",
				"sso.write",
			},
			invokeFunc: func(h Handler, c *gin.Context) {
				h.GetV1DatabaseRolesId(c, 1)
			},
		},
		{
			name:     "update role uses access_control.write",
			method:   http.MethodPatch,
			target:   "/v1/database/roles/1",
			expected: []string{"access_control.write"},
			invokeFunc: func(h Handler, c *gin.Context) {
				h.PatchV1DatabaseRolesId(c, 1)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rbac := &captureRBAC{}
			rr := httptest.NewRecorder()
			ginCtx, _ := gin.CreateTestContext(rr)
			ginCtx.Request = newAuthRequest(tt.method, tt.target)

			tt.invokeFunc(New(newHandlerContext(rbac)), ginCtx)

			if rr.Code != http.StatusForbidden {
				t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
			}
			if len(rbac.seen) != len(tt.expected) {
				t.Fatalf("permissions checked=%d want=%d seen=%v", len(rbac.seen), len(tt.expected), rbac.seen)
			}
			for i := range tt.expected {
				if rbac.seen[i] != tt.expected[i] {
					t.Fatalf("permission[%d]=%q want=%q all=%v", i, rbac.seen[i], tt.expected[i], rbac.seen)
				}
			}
		})
	}
}
