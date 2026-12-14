package dvrsync

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/config"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	sessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	camerarepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/camera"
	idempotencykeyrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/idempotency/key"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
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
	permissions []string
	denied      string
}

func (r *captureRBAC) HasPermission(_ context.Context, _ requestcontext.RequestContext, _ uint64, permission string, _ time.Time) (bool, error) {
	r.permissions = append(r.permissions, permission)
	return permission != r.denied, nil
}

type visibleDvrCameras struct {
	camerarepo.Repository
	err error
}

func (f *visibleDvrCameras) ListCamerasByDvr(context.Context, requestcontext.RequestContext, uint64) ([]cameraentity.Camera, error) {
	return []cameraentity.Camera{{ID: 8}}, f.err
}

type captureIdempotencyRepo struct {
	scope  string
	status idempotencykeyrepo.AcquireStatus
	cached map[string]any
}

func (r *captureIdempotencyRepo) AcquireIdempotencyKey(_ context.Context, _ requestcontext.RequestContext, scope, _, _ string, _ uint32) (idempotencykeyrepo.AcquireStatus, map[string]any, error) {
	r.scope = scope
	return r.status, r.cached, nil
}

func (*captureIdempotencyRepo) CompleteIdempotencyKey(_ context.Context, _ requestcontext.RequestContext, _ string, _ string, _ map[string]any, _ bool) error {
	return nil
}

func (*captureIdempotencyRepo) BeginIdempotencyExecution(_ context.Context, _ requestcontext.RequestContext, _, _ string) error {
	return nil
}

func newHandlerContext(rbac middleware.RBACChecker, idem idempotencykeyrepo.Repository) *shared.Context {
	deps := shared.Dependencies{
		TokenVerifier: tokenVerifierStub{},
		AuthSessions:  sessionRepoStub{},
		Idempotency:   idem,
		RBAC:          rbac,
	}
	cfg := config.Config{IdempotencyTTLSeconds: 60}
	return &shared.Context{
		Cfg:  cfg,
		Deps: deps,
		Mw:   middleware.New(cfg, deps.TokenVerifier, deps.AuthSessions, deps.RBAC, nil, nil, nil, nil),
	}
}

func TestPostV1VmsDvrDvrIdSyncPreview_UsesReadPermission(t *testing.T) {
	t.Parallel()

	rbac := &captureRBAC{}
	handlerCtx := newHandlerContext(rbac, nil)

	req := httptest.NewRequest(http.MethodPost, "/v1/vms/dvr/7/sync-preview", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rr := httptest.NewRecorder()
	ginCtx, _ := gin.CreateTestContext(rr)
	ginCtx.Request = req

	New(handlerCtx).PostV1VmsDvrDvrIdSyncPreview(ginCtx, 7)

	if len(rbac.permissions) == 0 {
		t.Fatalf("expected RBAC permission check to run")
	}
	if rbac.permissions[0] != "dvrs.read" {
		t.Fatalf("permission=%q want dvrs.read", rbac.permissions[0])
	}
}

func TestPostV1VmsDvrDvrIdSyncApply_UsesDvrScopeAndChecksCurrentAccess(t *testing.T) {
	t.Parallel()

	rbac := &captureRBAC{}
	idem := &captureIdempotencyRepo{
		status: idempotencykeyrepo.AcquireStatusAlreadyCompleted,
		cached: map[string]any{
			"__http_status":    float64(http.StatusOK),
			"__http_body_json": `{"data":{"items":[{"camera_id":8}]}}`,
		},
	}
	handlerCtx := newHandlerContext(rbac, idem)
	cameras := &visibleDvrCameras{}
	handlerCtx.Deps.VmsUC.Cameras = cameras
	router := gin.New()
	router.POST("/v1/vms/dvr/:dvr_id/sync-apply", func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("dvr_id"), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		New(handlerCtx).PostV1VmsDvrDvrIdSyncApply(c, id)
	})
	call := func(dvrID string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/vms/dvr/"+dvrID+"/sync-apply", strings.NewReader(`{"cameras":[]}`))
		req.Header.Set("Authorization", "Bearer test-token")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "same-key")
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}

	if rr := call("42"); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"camera_id":8`) {
		t.Fatalf("authorized replay status=%d body=%s", rr.Code, rr.Body.String())
	}
	scope := idem.scope
	if !strings.HasPrefix(scope, "gateway:v2:") || len(scope) > 64 {
		t.Fatalf("unexpected scope %q", scope)
	}
	if rr := call("00042"); rr.Code != http.StatusOK || idem.scope != scope {
		t.Fatalf("equivalent route returned %d with scope %q", rr.Code, idem.scope)
	}
	if rr := call("43"); rr.Code != http.StatusOK || idem.scope == scope {
		t.Fatalf("other DVR returned %d with scope %q", rr.Code, idem.scope)
	}

	rbac.denied = "dvrs.write"
	if rr := call("42"); rr.Code != http.StatusForbidden || strings.Contains(rr.Body.String(), `"camera_id"`) {
		t.Fatalf("revoked route permission status=%d body=%s", rr.Code, rr.Body.String())
	}
	rbac.denied = "cameras.write"
	if rr := call("42"); rr.Code != http.StatusForbidden || strings.Contains(rr.Body.String(), `"camera_id"`) {
		t.Fatalf("revoked secondary permission status=%d body=%s", rr.Code, rr.Body.String())
	}
	rbac.denied = ""
	cameras.err = interfaces.ErrNotFound
	if rr := call("42"); rr.Code != http.StatusNotFound || strings.Contains(rr.Body.String(), `"camera_id"`) {
		t.Fatalf("DVR outside current scope status=%d body=%s", rr.Code, rr.Body.String())
	}
}

var _ interfaces.AccessTokenVerifier = tokenVerifierStub{}
