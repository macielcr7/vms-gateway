package camera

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
	cataloguc "github.com/macielcr7/vms-gateway/internal/application/usecase/catalog"
	"github.com/macielcr7/vms-gateway/internal/config"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	sessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	camerarepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/camera"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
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

func (sessionRepoStub) CreateSession(context.Context, requestcontext.RequestContext, uint64, string, time.Time, string, string) (uint64, error) {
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

type allowRBAC struct{}

func (allowRBAC) HasPermission(context.Context, requestcontext.RequestContext, uint64, string, time.Time) (bool, error) {
	return true, nil
}

type cameraRepoStub struct {
	updateFn func(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64, patch cameraentity.CameraPatch) (cameraentity.Camera, error)
}

func (s cameraRepoStub) ListCameras(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, cameraentity.CameraStatus, uint32) ([]cameraentity.Camera, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}
func (s cameraRepoStub) GetCamera(context.Context, requestcontext.RequestContext, uint64) (cameraentity.Camera, error) {
	return cameraentity.Camera{}, nil
}
func (s cameraRepoStub) CreateCamera(context.Context, requestcontext.RequestContext, cameraentity.Camera) (cameraentity.Camera, error) {
	return cameraentity.Camera{}, nil
}
func (s cameraRepoStub) UpdateCamera(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64, patch cameraentity.CameraPatch) (cameraentity.Camera, error) {
	if s.updateFn != nil {
		return s.updateFn(ctx, rctx, cameraID, patch)
	}
	return cameraentity.Camera{}, nil
}
func (s cameraRepoStub) DeleteCamera(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	return false, nil
}
func (s cameraRepoStub) ListCamerasByDvr(context.Context, requestcontext.RequestContext, uint64) ([]cameraentity.Camera, error) {
	return nil, nil
}

var _ camerarepo.Repository = cameraRepoStub{}
var _ interfaces.AccessTokenVerifier = tokenVerifierStub{}

func TestPatchV1DatabaseCamerasId_AcceptsStreamTypeSub(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	repo := cameraRepoStub{
		updateFn: func(ctx context.Context, rctx requestcontext.RequestContext, cameraID uint64, patch cameraentity.CameraPatch) (cameraentity.Camera, error) {
			if cameraID != 1 {
				t.Fatalf("cameraID=%d", cameraID)
			}
			if patch.StreamType == nil || *patch.StreamType != cameraentity.StreamTypeSub {
				t.Fatalf("patch.StreamType=%v", patch.StreamType)
			}
			if patch.Status == nil || *patch.Status != cameraentity.CameraStatusActive {
				t.Fatalf("patch.Status=%v", patch.Status)
			}
			return cameraentity.Camera{
				ID:         cameraID,
				DvrID:      2,
				Name:       "Cam 1",
				StreamType: *patch.StreamType,
				Status:     *patch.Status,
			}, nil
		},
	}

	deps := shared.Dependencies{
		CatalogUC:     cataloguc.Usecase{Cameras: repo},
		TokenVerifier: tokenVerifierStub{},
		AuthSessions:  sessionRepoStub{},
		RBAC:          allowRBAC{},
	}

	handlerCtx := &shared.Context{
		Cfg:  config.Config{},
		Deps: deps,
		Mw:   middleware.New(config.Config{}, deps.TokenVerifier, deps.AuthSessions, deps.RBAC, nil, nil, nil, nil),
	}

	req := httptest.NewRequest(http.MethodPatch, "/v1/database/cameras/1", strings.NewReader(`{"stream_type":"sub","status":"active"}`))
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	ginCtx, _ := gin.CreateTestContext(rr)
	ginCtx.Request = req

	New(handlerCtx).PatchV1DatabaseCamerasId(ginCtx, 1)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}

	var resp openapi.CameraResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Data.StreamType == nil || *resp.Data.StreamType != openapi.CameraStreamTypeSub {
		t.Fatalf("stream_type=%v", resp.Data.StreamType)
	}
}

func TestPostV1DatabaseCameras_AcceptsChannelZero(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	deps := shared.Dependencies{
		CatalogUC: cataloguc.Usecase{Cameras: createCameraRepoStub{
			createFn: func(ctx context.Context, rctx requestcontext.RequestContext, in cameraentity.Camera) (cameraentity.Camera, error) {
				if in.Channel != 0 {
					t.Fatalf("channel=%d", in.Channel)
				}
				return cameraentity.Camera{
					ID:         10,
					DvrID:      in.DvrID,
					Channel:    in.Channel,
					Name:       in.Name,
					StreamType: in.StreamType,
					Status:     in.Status,
				}, nil
			},
		}},
		TokenVerifier: tokenVerifierStub{},
		AuthSessions:  sessionRepoStub{},
		RBAC:          allowRBAC{},
	}

	handlerCtx := &shared.Context{
		Cfg:  config.Config{},
		Deps: deps,
		Mw:   middleware.New(config.Config{}, deps.TokenVerifier, deps.AuthSessions, deps.RBAC, nil, nil, nil, nil),
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/database/cameras", strings.NewReader(`{"dvr_id":1,"channel":0,"name":"Cam Zero","stream_type":"main"}`))
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	ginCtx, _ := gin.CreateTestContext(rr)
	ginCtx.Request = req

	New(handlerCtx).PostV1DatabaseCameras(ginCtx)

	if rr.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}

	var resp openapi.CameraResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Data.Channel == nil || *resp.Data.Channel != 0 {
		t.Fatalf("channel=%v", resp.Data.Channel)
	}
}

type createCameraRepoStub struct {
	createFn func(ctx context.Context, rctx requestcontext.RequestContext, in cameraentity.Camera) (cameraentity.Camera, error)
}

func (s createCameraRepoStub) ListCameras(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, cameraentity.CameraStatus, uint32) ([]cameraentity.Camera, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}
func (s createCameraRepoStub) GetCamera(context.Context, requestcontext.RequestContext, uint64) (cameraentity.Camera, error) {
	return cameraentity.Camera{}, nil
}
func (s createCameraRepoStub) CreateCamera(ctx context.Context, rctx requestcontext.RequestContext, in cameraentity.Camera) (cameraentity.Camera, error) {
	if s.createFn != nil {
		return s.createFn(ctx, rctx, in)
	}
	return cameraentity.Camera{}, nil
}
func (s createCameraRepoStub) UpdateCamera(context.Context, requestcontext.RequestContext, uint64, cameraentity.CameraPatch) (cameraentity.Camera, error) {
	return cameraentity.Camera{}, nil
}
func (s createCameraRepoStub) DeleteCamera(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	return false, nil
}
func (s createCameraRepoStub) ListCamerasByDvr(context.Context, requestcontext.RequestContext, uint64) ([]cameraentity.Camera, error) {
	return nil, nil
}
