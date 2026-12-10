package grpcdb

import (
	"context"
	"errors"
	"testing"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	leasepb "github.com/macielcr7/vms-proto-go/gen/database/lease"
	"google.golang.org/grpc"
)

type fakeLeaseClient struct {
	getResp   *leasepb.GetDvrLeaseResponse
	countResp *leasepb.CountActiveDvrLeasesByOwnerResponse
	err       error
}

func (f *fakeLeaseClient) AcquireOrRenewDvrLease(context.Context, *leasepb.AcquireOrRenewDvrLeaseRequest, ...grpc.CallOption) (*leasepb.AcquireOrRenewDvrLeaseResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeLeaseClient) ReleaseDvrLease(context.Context, *leasepb.ReleaseDvrLeaseRequest, ...grpc.CallOption) (*leasepb.ReleaseDvrLeaseResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeLeaseClient) GetDvrLease(context.Context, *leasepb.GetDvrLeaseRequest, ...grpc.CallOption) (*leasepb.GetDvrLeaseResponse, error) {
	return f.getResp, f.err
}

func (f *fakeLeaseClient) CountActiveDvrLeasesByOwner(context.Context, *leasepb.CountActiveDvrLeasesByOwnerRequest, ...grpc.CallOption) (*leasepb.CountActiveDvrLeasesByOwnerResponse, error) {
	return f.countResp, f.err
}

func TestNew_AssignsClient(t *testing.T) {
	client := &grpcdbshared.Client{}
	repo := New(client)
	if repo == nil || repo.client != client {
		t.Fatalf("repo=%+v", repo)
	}
}

func TestRepository_GetDvrLease_MapsResponse(t *testing.T) {
	repo := New(&grpcdbshared.Client{Lease: &fakeLeaseClient{
		getResp: &leasepb.GetDvrLeaseResponse{
			Lease: &leasepb.DvrEngineLease{
				DvrId:               15,
				OwnerEngineId:       "engine-a",
				OwnerAddr:           "engine-a:50052",
				FencingToken:        9,
				RemainingTtlSeconds: 30,
				Expired:             false,
			},
		},
	}})

	item, err := repo.GetDvrLease(context.Background(), requestcontext.RequestContext{}, 15)
	if err != nil {
		t.Fatalf("GetDvrLease error: %v", err)
	}
	if item.DvrID != 15 || item.OwnerEngineID != "engine-a" || item.OwnerAddr != "engine-a:50052" {
		t.Fatalf("item=%+v", item)
	}
}

func TestRepository_CountActiveDvrLeasesByOwner_MapsResponse(t *testing.T) {
	repo := New(&grpcdbshared.Client{Lease: &fakeLeaseClient{
		countResp: &leasepb.CountActiveDvrLeasesByOwnerResponse{
			Counts: []*leasepb.DvrEngineLeaseOwnerCount{
				{OwnerEngineId: "engine-a", ActiveDvrCount: 3},
				nil,
			},
		},
	}})

	items, err := repo.CountActiveDvrLeasesByOwner(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("CountActiveDvrLeasesByOwner error: %v", err)
	}
	if len(items) != 2 || items[0].OwnerEngineID != "engine-a" || items[0].ActiveDvrCount != 3 {
		t.Fatalf("items=%+v", items)
	}
}
