package grpcdb

import (
	"context"
	"fmt"

	condominiumentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/condominium"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	domainpagination "github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) ListCondominiums(ctx context.Context, rctx requestcontext.RequestContext, p domainpagination.Pagination, status condominiumentity.Status) ([]condominiumentity.Condominium, domainpagination.Meta, error) {
	resp, err := r.client.Catalog.ListCondominiums(ctx, &catalogpb.ListCondominiumsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Pagination: &catalogpb.PaginationRequest{
			Page:    p.Page,
			PerPage: p.PerPage,
			Sort:    p.Sort,
			Order:   p.Order,
			Query:   p.Query,
		},
		Status: toPBStatus(status),
	})
	if err != nil {
		return nil, domainpagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}

	items := make([]condominiumentity.Condominium, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		if item == nil {
			continue
		}
		items = append(items, toDomain(item))
	}

	meta := domainpagination.Meta{}
	if resp.GetMeta() != nil {
		meta = domainpagination.Meta{Page: resp.Meta.Page, PerPage: resp.Meta.PerPage, Total: resp.Meta.Total}
	}
	return items, meta, nil
}

func (r *Repository) GetCondominium(ctx context.Context, rctx requestcontext.RequestContext, condominiumID uint64) (condominiumentity.Condominium, error) {
	resp, err := r.client.Catalog.GetCondominium(ctx, &catalogpb.GetCondominiumRequest{
		Context:       grpcdbshared.ToCommonRequestContext(rctx),
		CondominiumId: condominiumID,
	})
	if err != nil {
		return condominiumentity.Condominium{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetCondominium() == nil {
		return condominiumentity.Condominium{}, fmt.Errorf("missing condominium in response")
	}
	return toDomain(resp.GetCondominium()), nil
}

func (r *Repository) CreateCondominium(ctx context.Context, rctx requestcontext.RequestContext, in condominiumentity.Condominium) (condominiumentity.Condominium, error) {
	resp, err := r.client.Catalog.CreateCondominium(ctx, &catalogpb.CreateCondominiumRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Name:    in.Name,
		Address: in.Address,
		Status:  toPBStatus(in.Status),
	})
	if err != nil {
		return condominiumentity.Condominium{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetCondominium() == nil {
		return condominiumentity.Condominium{}, fmt.Errorf("missing condominium in response")
	}
	return r.GetCondominium(ctx, rctx, resp.GetCondominium().GetId())
}

func (r *Repository) UpdateCondominium(ctx context.Context, rctx requestcontext.RequestContext, condominiumID uint64, patch condominiumentity.Patch) (condominiumentity.Condominium, error) {
	req := &catalogpb.UpdateCondominiumRequest{
		Context:       grpcdbshared.ToCommonRequestContext(rctx),
		CondominiumId: condominiumID,
	}
	req.Name = patch.Name
	req.Address = patch.Address
	if patch.Status != nil {
		status := toPBStatus(*patch.Status)
		req.Status = &status
	}

	resp, err := r.client.Catalog.UpdateCondominium(ctx, req)
	if err != nil {
		return condominiumentity.Condominium{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetCondominium() == nil {
		return condominiumentity.Condominium{}, fmt.Errorf("missing condominium in response")
	}
	return r.GetCondominium(ctx, rctx, resp.GetCondominium().GetId())
}

func (r *Repository) DeleteCondominium(ctx context.Context, rctx requestcontext.RequestContext, condominiumID uint64) (bool, error) {
	resp, err := r.client.Catalog.DeleteCondominium(ctx, &catalogpb.DeleteCondominiumRequest{
		Context:       grpcdbshared.ToCommonRequestContext(rctx),
		CondominiumId: condominiumID,
	})
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetDeleted(), nil
}

func toPBStatus(status condominiumentity.Status) catalogpb.CondominiumStatus {
	switch status {
	case condominiumentity.StatusActive:
		return catalogpb.CondominiumStatus_CONDOMINIUM_STATUS_ACTIVE
	case condominiumentity.StatusInactive:
		return catalogpb.CondominiumStatus_CONDOMINIUM_STATUS_INACTIVE
	default:
		return catalogpb.CondominiumStatus_CONDOMINIUM_STATUS_UNSPECIFIED
	}
}

func toDomain(item *catalogpb.Condominium) condominiumentity.Condominium {
	if item == nil {
		return condominiumentity.Condominium{}
	}

	status := condominiumentity.StatusUnspecified
	switch item.GetStatus() {
	case catalogpb.CondominiumStatus_CONDOMINIUM_STATUS_ACTIVE:
		status = condominiumentity.StatusActive
	case catalogpb.CondominiumStatus_CONDOMINIUM_STATUS_INACTIVE:
		status = condominiumentity.StatusInactive
	}

	return condominiumentity.Condominium{
		ID:        item.GetId(),
		Name:      item.GetName(),
		Address:   item.GetAddress(),
		Status:    status,
		CreatedAt: grpcdbshared.TsToTime(item.GetCreatedAt()),
		UpdatedAt: grpcdbshared.TsToTime(item.GetUpdatedAt()),
	}
}
