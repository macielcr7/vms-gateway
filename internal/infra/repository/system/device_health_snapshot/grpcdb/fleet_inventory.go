package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	fleetrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/fleet_inventory"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	alertgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/system/alert/grpcdb"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (r *Repository) ListFleetInventory(ctx context.Context, rctx requestcontext.RequestContext, f fleetrepo.Filter) ([]fleetrepo.Item, uint64, error) {
	resp, err := r.client.System.ListSystemFleetInventory(ctx, &systempb.ListSystemFleetInventoryRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx), DeviceType: f.DeviceType, Status: f.Status, Query: f.Query,
		AttentionOnly: f.AttentionOnly, OfflineFirst: f.OfflineFirst, WithAlert: f.WithAlert, LastAlertSeverity: f.LastAlertSeverity, LastAlertState: f.LastAlertState,
		Limit: f.Limit, Offset: f.Offset, AfterId: f.AfterID, AfterStatus: f.AfterStatus, SkipTotal: f.SkipTotal,
	})
	if status.Code(err) == codes.Unimplemented {
		return nil, 0, fleetrepo.ErrUnsupported
	}
	if err != nil {
		return nil, 0, grpcdbshared.MapGRPCError(err)
	}
	if resp == nil || len(resp.Items) > int(f.Limit) {
		return nil, 0, fmt.Errorf("invalid fleet inventory page")
	}
	out := make([]fleetrepo.Item, 0, len(resp.Items))
	for _, in := range resp.Items {
		catalog, err := toDomainSnapshot(in.GetCatalog())
		if err != nil || catalog.ResourceType != f.DeviceType || !in.GetUpdatedAt().IsValid() {
			return nil, 0, fmt.Errorf("invalid fleet catalog entry")
		}
		item := fleetrepo.Item{Catalog: catalog, UpdatedAt: in.UpdatedAt.AsTime()}
		if p := in.LastAlert; p != nil {
			if p.GetResourceType() != catalog.ResourceType || p.GetResourceId() != catalog.ResourceID {
				return nil, 0, fmt.Errorf("fleet alert resource mismatch")
			}
			a := alertgrpcdb.ToDomainAlert(p)
			item.LastAlert = &a
		}
		if in.LatestSnapshot != nil {
			snapshot, err := toDomainSnapshot(in.LatestSnapshot)
			if err != nil || snapshot.ResourceID != catalog.ResourceID || snapshot.ResourceType != catalog.ResourceType {
				return nil, 0, fmt.Errorf("fleet snapshot resource mismatch")
			}
			item.LatestSnapshot = &snapshot
		}
		out = append(out, item)
	}
	// Only a successful response explicitly marked as truncated may trigger
	// another read. In particular, never retry a busy database.
	if resp.Truncated {
		if len(out) == 0 || len(out) >= int(f.Limit) {
			return nil, 0, fmt.Errorf("invalid fleet inventory cursor")
		}
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		last := out[len(out)-1].Catalog
		f.Limit -= uint32(len(out))
		f.AfterID, f.AfterStatus, f.Offset, f.SkipTotal = last.ResourceID, last.Status, 0, true
		rest, _, err := r.ListFleetInventory(ctx, rctx, f)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, rest...)
	}
	return out, resp.Total, nil
}

var _ fleetrepo.Repository = (*Repository)(nil)
