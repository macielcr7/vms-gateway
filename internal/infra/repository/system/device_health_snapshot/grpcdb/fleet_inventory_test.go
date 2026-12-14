package grpcdb

import (
	"context"
	"errors"
	"testing"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	fleetrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/fleet_inventory"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type inventoryClient struct {
	systempb.VmsDatabaseSystemServiceClient
	calls []*systempb.ListSystemFleetInventoryRequest
	err   error
}

func (c *inventoryClient) ListSystemFleetInventory(_ context.Context, req *systempb.ListSystemFleetInventoryRequest, _ ...grpc.CallOption) (*systempb.ListSystemFleetInventoryResponse, error) {
	c.calls = append(c.calls, req)
	if c.err != nil {
		return nil, c.err
	}
	out := &systempb.ListSystemFleetInventoryResponse{Total: 200, Truncated: req.Limit > 50}
	for i := uint64(1); i <= uint64(min(req.Limit, 50)); i++ {
		id := max(req.Offset, req.AfterId) + i
		open, closed := true, false
		catalog := &systempb.SystemDeviceHealthSnapshot{ResourceType: req.DeviceType, ResourceId: id, Source: "catalog", Name: "Camera", Status: "active"}
		snapshot := &systempb.SystemDeviceHealthSnapshot{ResourceType: req.DeviceType, ResourceId: id, Source: "engine", Name: "Camera", Status: "active", ConnectivityAlertOpen: &open, VideoDegradationOpen: &closed}
		out.Items = append(out.Items, &systempb.SystemFleetInventoryItem{Catalog: catalog, LatestSnapshot: snapshot, UpdatedAt: timestamppb.Now(), LastAlert: &systempb.SystemAlert{Id: id, ResourceId: &id, ResourceType: &req.DeviceType, AlertType: "OTHER"}})
	}
	return out, nil
}

func TestFleetInventoryMappingAndOversizedResponse(t *testing.T) {
	c := &inventoryClient{}
	r := New(&grpcdbshared.Client{System: c})
	f := fleetrepo.Filter{DeviceType: "camera", Offset: 100, Limit: 100, LastAlertState: "open", Query: "abc"}
	rows, total, err := r.ListFleetInventory(t.Context(), requestcontext.RequestContext{CondominiumID: 12}, f)
	if err != nil || len(c.calls) != 2 || len(rows) != 100 || total != 200 {
		t.Fatalf("RPCs=%d rows=%d total=%d err=%v", len(c.calls), len(rows), total, err)
	}
	for _, req := range c.calls {
		if req.Context.GetCondominiumId() != 12 || req.Query != "abc" || req.LastAlertState != "open" {
			t.Fatalf("lost scope or filter: %v", req)
		}
	}
	if last := c.calls[1]; last.AfterId != 150 || last.Offset != 0 || !last.SkipTotal {
		t.Fatalf("bad split cursor %v", last)
	}
	for i, row := range rows {
		if row.Catalog.ResourceID != uint64(i+101) || row.LastAlert.AlertType != "OTHER" || !*row.LatestSnapshot.ConnectivityAlertOpen || *row.LatestSnapshot.VideoDegradationOpen {
			t.Fatalf("wrong row %+v", row)
		}
	}
	c.err = status.Error(codes.ResourceExhausted, "database capacity exhausted")
	if _, _, err := r.ListFleetInventory(t.Context(), requestcontext.RequestContext{}, f); err == nil || len(c.calls) != 3 {
		t.Fatalf("busy database was retried: calls=%d err=%v", len(c.calls), err)
	}
	c.err = status.Error(codes.Unimplemented, "old database")
	if _, _, err := r.ListFleetInventory(t.Context(), requestcontext.RequestContext{}, f); !errors.Is(err, fleetrepo.ErrUnsupported) {
		t.Fatalf("legacy err=%v", err)
	}
}
