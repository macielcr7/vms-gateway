package dvr_engine_lease

import (
	"context"
	"testing"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	leaseentity "github.com/macielcr7/vms-gateway/internal/domain/entity/lease/dvr_engine_lease"
)

type repositoryStub struct{}

func (repositoryStub) GetDvrLease(context.Context, requestcontext.RequestContext, uint64) (leaseentity.Lease, error) {
	return leaseentity.Lease{DvrID: 7, OwnerEngineID: "engine-0"}, nil
}

func (repositoryStub) CountActiveDvrLeasesByOwner(context.Context, requestcontext.RequestContext) ([]leaseentity.OwnerCount, error) {
	return []leaseentity.OwnerCount{{OwnerEngineID: "engine-0", ActiveDvrCount: 3}}, nil
}

func TestRepositoryInterfaceContract(t *testing.T) {
	t.Parallel()

	var repo Repository = repositoryStub{}
	lease, err := repo.GetDvrLease(context.Background(), requestcontext.RequestContext{}, 7)
	if err != nil {
		t.Fatalf("GetDvrLease error: %v", err)
	}
	counts, err := repo.CountActiveDvrLeasesByOwner(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("CountActiveDvrLeasesByOwner error: %v", err)
	}
	if lease.DvrID != 7 || lease.OwnerEngineID != "engine-0" || len(counts) != 1 || counts[0].ActiveDvrCount != 3 {
		t.Fatalf("lease=%+v counts=%+v", lease, counts)
	}
}
