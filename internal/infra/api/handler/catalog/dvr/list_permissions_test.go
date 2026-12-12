package dvr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	cataloguc "github.com/macielcr7/vms-gateway/internal/application/usecase/catalog"
	"github.com/macielcr7/vms-gateway/internal/config"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	sessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	authsessions "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/session"
	dvrrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/dvr"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type listTokenVerifier struct{}

func (listTokenVerifier) VerifyAccessToken(string, time.Time) (sessionentity.Session, error) {
	return listSession(), nil
}

type listSessions struct{ authsessions.Repository }

func (listSessions) GetSession(context.Context, requestcontext.RequestContext, uint64) (sessionentity.Session, error) {
	return listSession(), nil
}

func listSession() sessionentity.Session {
	return sessionentity.Session{SessionID: 7, UserID: 11, RoleID: 13, IsActive: true, ExpiresAt: time.Now().UTC().Add(5 * time.Minute)}
}

type listDvrRepository struct {
	dvrrepo.Repository
	calls int
}

func (r *listDvrRepository) ListDvrs(context.Context, requestcontext.RequestContext, pagination.Pagination, dvrentity.DvrStatus, string) ([]dvrentity.Dvr, pagination.Meta, error) {
	r.calls++
	items := make([]dvrentity.Dvr, 20)
	for i := range items {
		items[i] = dvrentity.Dvr{ID: uint64(i + 1), Name: fmt.Sprintf("DVR %d", i+1), CondominiumID: uint64(i + 101), CondominiumName: fmt.Sprintf("Condomínio %d", i+1), IPAddress: "10.0.0.1", Username: "admin", Manufacturer: "dahua", Status: dvrentity.DvrStatusActive}
	}
	return items, pagination.Meta{Page: 1, PerPage: 20, Total: 20}, nil
}

type listDvrRBAC struct {
	allowCondo bool
	failCondo  bool
	calls      []string
}

func (r *listDvrRBAC) HasPermission(_ context.Context, _ requestcontext.RequestContext, _ uint64, permission string, _ time.Time) (bool, error) {
	r.calls = append(r.calls, permission)
	if permission == "dvrs.read" {
		return true, nil
	}
	if permission == "condominiums.read" && r.failCondo {
		return false, errors.New("rbac unavailable")
	}
	return permission == "condominiums.read" && r.allowCondo, nil
}

func TestListDvrsIncludesCondominiumNamesOnlyWithPermission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name       string
		allowCondo bool
		failCondo  bool
		wantNames  bool
	}{
		{name: "allowed", allowCondo: true, wantNames: true},
		{name: "denied"},
		{name: "lookup failure", failCondo: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &listDvrRepository{}
			rbac := &listDvrRBAC{allowCondo: tc.allowCondo, failCondo: tc.failCondo}
			deps := shared.Dependencies{CatalogUC: cataloguc.Usecase{Dvrs: repo}, TokenVerifier: listTokenVerifier{}, AuthSessions: listSessions{}, RBAC: rbac}
			rr := httptest.NewRecorder()
			ginCtx, _ := gin.CreateTestContext(rr)
			ginCtx.Request = httptest.NewRequest(http.MethodGet, "/v1/database/dvrs", nil)
			ginCtx.Request.Header.Set("Authorization", "Bearer test-token")
			New(shared.NewContext(config.Config{}, deps)).GetV1DatabaseDvrs(ginCtx, openapi.GetV1DatabaseDvrsParams{})

			if rr.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
			}
			var response openapi.DvrListResponse
			if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if repo.calls != 1 || len(response.Items) != 20 || len(rbac.calls) != 2 || rbac.calls[0] != "dvrs.read" || rbac.calls[1] != "condominiums.read" {
				t.Fatalf("listCalls=%d items=%d permission checks=%v", repo.calls, len(response.Items), rbac.calls)
			}
			for i, item := range response.Items {
				if tc.wantNames && (item.CondominiumName == nil || *item.CondominiumName != fmt.Sprintf("Condomínio %d", i+1)) {
					t.Fatalf("item %d condominium_name=%v", i, item.CondominiumName)
				}
				if !tc.wantNames && item.CondominiumName != nil {
					t.Fatalf("item %d leaked condominium_name=%q", i, *item.CondominiumName)
				}
			}
		})
	}
}
