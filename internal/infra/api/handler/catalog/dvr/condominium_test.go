package dvr

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cataloguc "github.com/macielcr7/vms-gateway/internal/application/usecase/catalog"
	"github.com/macielcr7/vms-gateway/internal/config"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	dvrrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/dvr"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
)

type editAccess struct{}

func (editAccess) HasPermission(_ context.Context, _ requestcontext.RequestContext, _ uint64, permission string, _ time.Time) (bool, error) {
	return permission == "dvrs.write", nil
}

type editRepo struct {
	dvrrepo.Repository
	patch *dvrentity.DvrPatch
	err   error
}

func (repo *editRepo) UpdateDvr(_ context.Context, _ requestcontext.RequestContext, id uint64, patch dvrentity.DvrPatch) (dvrentity.Dvr, error) {
	repo.patch = &patch
	return dvrentity.Dvr{ID: id}, repo.err
}

func TestDvrCondominiumPatch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		body  string
		err   error
		want  int
		clear bool
		id    uint64
	}{
		{`{"name":"Bloco"}`, nil, 200, false, 0},
		{`{"condominium_id":7}`, nil, 200, false, 7},
		{`{"clear_condominium":true}`, nil, 200, true, 0},
		{`{"clear_condominium":true,"condominium_id":7}`, nil, 400, false, 0},
		{`{"condominium_id":0}`, nil, 400, false, 0},
		{`{"clear_condominium":true}`, interfaces.ErrDvrCondominiumInUse, 409, true, 0},
	} {
		t.Run(tc.body, func(t *testing.T) {
			repo := &editRepo{err: tc.err}
			deps := shared.Dependencies{CatalogUC: cataloguc.Usecase{Dvrs: repo}, TokenVerifier: listTokenVerifier{}, AuthSessions: listSessions{}, RBAC: editAccess{}}
			rr := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rr)
			c.Request = httptest.NewRequest(http.MethodPatch, "/v1/database/dvrs/12", strings.NewReader(tc.body))
			c.Request.Header.Set("Authorization", "Bearer test-token")
			c.Request.Header.Set("Content-Type", "application/json")
			New(shared.NewContext(config.Config{}, deps)).PatchV1DatabaseDvrsId(c, 12)
			if rr.Code != tc.want || (tc.want == 409 && !strings.Contains(rr.Body.String(), "dvr_condominium_in_use")) {
				t.Fatalf("status=%d %s", rr.Code, rr.Body.String())
			}
			if tc.want == 400 {
				if repo.patch != nil {
					t.Fatal("invalid patch reached repository")
				}
				return
			}
			if p := repo.patch; p == nil || p.ClearCondominium != tc.clear || (p.CondominiumID == nil) != (tc.id == 0) || (tc.id > 0 && *p.CondominiumID != tc.id) {
				t.Fatalf("unexpected patch %+v", p)
			}
		})
	}
}
