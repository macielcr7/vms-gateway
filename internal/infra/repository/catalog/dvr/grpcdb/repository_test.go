package grpcdb

import (
	"context"
	"errors"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	corepb "github.com/macielcr7/vms-proto-go/gen/database/core"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type catalogUpdate struct {
	catalogpb.VmsDatabaseCatalogServiceClient
	req *catalogpb.UpdateDvrRequest
	err error
}

func (c *catalogUpdate) UpdateDvr(_ context.Context, req *catalogpb.UpdateDvrRequest, _ ...grpc.CallOption) (*catalogpb.UpdateDvrResponse, error) {
	c.req = req
	return &catalogpb.UpdateDvrResponse{Dvr: &corepb.Dvr{Id: req.DvrId, CondominiumId: 3}}, c.err
}

func TestDvrUpdateRejectsIgnoredAssociation(t *testing.T) {
	for _, err := range []error{nil, status.Error(codes.FailedPrecondition, "dvr_condominium_in_use")} {
		for _, clear := range []bool{true, false} {
			c := &catalogUpdate{err: err}
			repo := New(&grpcdbshared.Client{Catalog: c})
			target := uint64(13)
			patch := dvr.DvrPatch{ClearCondominium: clear}
			if !clear {
				patch.CondominiumID = &target
			}
			_, got := repo.UpdateDvr(t.Context(), requestcontext.RequestContext{}, 22, patch)
			if !errors.Is(got, interfaces.ErrDvrCondominiumInUse) || c.req.ClearCondominium != clear || c.req.CondominiumId != patch.CondominiumID {
				t.Fatalf("err=%v clear=%t patch=%v", got, clear, c.req)
			}
		}
	}
}
