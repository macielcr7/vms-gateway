package rolepermission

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
		expected   string
		invokeFunc func(Handler, *gin.Context)
	}{
		{
			name:     "list role permissions uses access_control.read",
			method:   http.MethodGet,
			target:   "/v1/database/role_permissions",
			expected: "access_control.read",
			invokeFunc: func(h Handler, c *gin.Context) {
				h.GetV1DatabaseRolePermissions(c, openapi.GetV1DatabaseRolePermissionsParams{})
			},
		},
		{
			name:     "create role permission uses access_control.write",
			method:   http.MethodPost,
			target:   "/v1/database/role_permissions",
			expected: "access_control.write",
			invokeFunc: func(h Handler, c *gin.Context) {
				h.PostV1DatabaseRolePermissions(c)
			},
		},
		{
			name:     "delete role permission uses access_control.delete",
			method:   http.MethodDelete,
			target:   "/v1/database/role_permissions/1",
			expected: "access_control.delete",
			invokeFunc: func(h Handler, c *gin.Context) {
				h.DeleteV1DatabaseRolePermissionsId(c, 1)
			},
		},
		{
			name:     "get role permission uses access_control.read",
			method:   http.MethodGet,
			target:   "/v1/database/role_permissions/1",
			expected: "access_control.read",
			invokeFunc: func(h Handler, c *gin.Context) {
				h.GetV1DatabaseRolePermissionsId(c, 1)
			},
		},
		{
			name:     "update role permission uses access_control.write",
			method:   http.MethodPatch,
			target:   "/v1/database/role_permissions/1",
			expected: "access_control.write",
			invokeFunc: func(h Handler, c *gin.Context) {
				h.PatchV1DatabaseRolePermissionsId(c, 1)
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
			if len(rbac.seen) != 1 {
				t.Fatalf("permissions checked=%d", len(rbac.seen))
			}
			if rbac.seen[0] != tt.expected {
				t.Fatalf("permission=%q want=%q", rbac.seen[0], tt.expected)
			}
		})
	}
}
