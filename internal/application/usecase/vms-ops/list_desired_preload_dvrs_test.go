package vmsops

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type desiredPreloadDvrsRepoStub struct {
	listPageByNumber map[uint32][]dvr.Dvr
	listMetaByNumber map[uint32]pagination.Meta
	runtimeByDvrID   map[uint64]dvr.Dvr
}

func (s desiredPreloadDvrsRepoStub) ListDvrs(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, _ dvr.DvrStatus, _ string) ([]dvr.Dvr, pagination.Meta, error) {
	return s.listPageByNumber[p.Page], s.listMetaByNumber[p.Page], nil
}

func (s desiredPreloadDvrsRepoStub) GetDvr(context.Context, requestcontext.RequestContext, uint64) (dvr.Dvr, error) {
	panic("not used")
}

func (s desiredPreloadDvrsRepoStub) CreateDvr(context.Context, requestcontext.RequestContext, dvr.Dvr, string) (dvr.Dvr, error) {
	panic("not used")
}

func (s desiredPreloadDvrsRepoStub) UpdateDvr(context.Context, requestcontext.RequestContext, uint64, dvr.DvrPatch) (dvr.Dvr, error) {
	panic("not used")
}

func (s desiredPreloadDvrsRepoStub) DeleteDvr(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("not used")
}

func (s desiredPreloadDvrsRepoStub) GetDvrRuntime(_ context.Context, _ requestcontext.RequestContext, dvrID uint64) (dvr.Dvr, error) {
	return s.runtimeByDvrID[dvrID], nil
}

func TestListDesiredPreloadDvrs_FiltersAndSortsActiveRuntimeDvrs(t *testing.T) {
	u := Usecase{
		Dvrs: desiredPreloadDvrsRepoStub{
			listPageByNumber: map[uint32][]dvr.Dvr{
				1: {
					{ID: 3, Status: dvr.DvrStatusOffline},
					{ID: 2, Status: dvr.DvrStatusActive},
					{ID: 1, Status: dvr.DvrStatusError},
				},
				2: {
					{ID: 4, Status: dvr.DvrStatusInactive},
				},
			},
			listMetaByNumber: map[uint32]pagination.Meta{
				1: {Page: 1, PerPage: 2, Total: 4},
				2: {Page: 2, PerPage: 2, Total: 4},
			},
			runtimeByDvrID: map[uint64]dvr.Dvr{
				1: {ID: 1, IPAddress: "10.0.0.1", Port: 37777, Username: "u1", Password: "p1", Manufacturer: "dahua", Model: "x1"},
				2: {ID: 2, IPAddress: "10.0.0.2", Port: 37777, Username: "u2", Password: "p2", Manufacturer: "intelbras", Model: "x2"},
			},
		},
		GlobalTimeout: time.Second,
	}

	out, err := u.ListDesiredPreloadDvrs(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("len(out)=%d want 2", len(out))
	}
	if out[0].ID != 1 || out[1].ID != 2 {
		t.Fatalf("unexpected dvr ordering: %+v", []uint64{out[0].ID, out[1].ID})
	}
	if out[0].IPAddress != "10.0.0.1" || out[1].IPAddress != "10.0.0.2" {
		t.Fatalf("unexpected runtime payload: %+v", out)
	}
	if out[1].Manufacturer != dvr.ManufacturerDahua {
		t.Fatalf("expected normalized manufacturer, got %+v", out[1])
	}
	u.AutomaticDVRIDs = map[uint64]bool{2: true}
	selected, err := u.ListDesiredPreloadDvrs(t.Context(), requestcontext.RequestContext{})
	if err != nil || len(selected) != 1 || selected[0].ID != 2 {
		t.Fatalf("unexpected filtered preload: count=%d err=%v", len(selected), err)
	}
}
