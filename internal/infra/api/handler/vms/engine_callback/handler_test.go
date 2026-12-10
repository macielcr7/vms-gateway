package enginecallback

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	vmsopsuc "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	"github.com/macielcr7/vms-gateway/internal/config"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	handlershared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
)

type preloadDvrsRepoStub struct {
	listPageByNumber map[uint32][]dvr.Dvr
	listMetaByNumber map[uint32]pagination.Meta
	runtimeByDvrID   map[uint64]dvr.Dvr
}

func (s preloadDvrsRepoStub) ListDvrs(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, _ dvr.DvrStatus, _ string) ([]dvr.Dvr, pagination.Meta, error) {
	return s.listPageByNumber[p.Page], s.listMetaByNumber[p.Page], nil
}

func (s preloadDvrsRepoStub) GetDvr(context.Context, requestcontext.RequestContext, uint64) (dvr.Dvr, error) {
	panic("not used")
}

func (s preloadDvrsRepoStub) CreateDvr(context.Context, requestcontext.RequestContext, dvr.Dvr, string) (dvr.Dvr, error) {
	panic("not used")
}

func (s preloadDvrsRepoStub) UpdateDvr(context.Context, requestcontext.RequestContext, uint64, dvr.DvrPatch) (dvr.Dvr, error) {
	panic("not used")
}

func (s preloadDvrsRepoStub) DeleteDvr(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("not used")
}

func (s preloadDvrsRepoStub) GetDvrRuntime(_ context.Context, _ requestcontext.RequestContext, dvrID uint64) (dvr.Dvr, error) {
	return s.runtimeByDvrID[dvrID], nil
}

func TestHandler_GetInternalV1EnginePreloadDvrsDesired_ReturnsSortedRuntimeDvrs(t *testing.T) {
	gin.SetMode(gin.TestMode)

	ctx := handlershared.NewContext(config.Config{
		EngineCallbackSecret: "test-secret",
	}, handlershared.Dependencies{
		VmsUC: vmsopsuc.Usecase{
			Dvrs: preloadDvrsRepoStub{
				listPageByNumber: map[uint32][]dvr.Dvr{
					1: {
						{ID: 2, Status: dvr.DvrStatusActive},
						{ID: 1, Status: dvr.DvrStatusError},
						{ID: 3, Status: dvr.DvrStatusInactive},
					},
				},
				listMetaByNumber: map[uint32]pagination.Meta{
					1: {Page: 1, PerPage: 100, Total: 3},
				},
				runtimeByDvrID: map[uint64]dvr.Dvr{
					1: {ID: 1, IPAddress: "10.0.0.1", Port: 37777, Username: "u1", Password: "p1", Manufacturer: "dahua", Model: "A"},
					2: {ID: 2, IPAddress: "10.0.0.2", Port: 37778, Username: "u2", Password: "p2", Manufacturer: "intelbras", Model: "B"},
				},
			},
			GlobalTimeout: time.Second,
		},
	})
	h := New(ctx)

	rr := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rr)
	req := httptest.NewRequest(http.MethodGet, "http://example.test/internal/v1/engine/preload-dvrs/desired", nil)
	req.Header.Set("X-Engine-Callback-Secret", "test-secret")
	c.Request = req

	h.GetInternalV1EnginePreloadDvrsDesired(c)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}

	var resp desiredPreloadDvrsResponseDTO
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(resp.Dvrs) != 2 {
		t.Fatalf("len(resp.dvrs)=%d want 2", len(resp.Dvrs))
	}
	if resp.Dvrs[0].DvrID != 1 || resp.Dvrs[1].DvrID != 2 {
		t.Fatalf("unexpected order: %+v", []uint64{resp.Dvrs[0].DvrID, resp.Dvrs[1].DvrID})
	}
	if resp.Dvrs[0].IPAddress != "10.0.0.1" {
		t.Fatalf("resp.dvrs[0]=%+v", resp.Dvrs[0])
	}
	if resp.Dvrs[1].Manufacturer != dvr.ManufacturerDahua {
		t.Fatalf("resp.dvrs[1]=%+v", resp.Dvrs[1])
	}
}
