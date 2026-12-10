package catalog

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	condominiumentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/condominium"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

func (u Usecase) ListCondominiums(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, status condominiumentity.Status) ([]condominiumentity.Condominium, pagination.Meta, error) {
	if u.Condominiums == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	return u.Condominiums.ListCondominiums(ctx, rctx, p, status)
}

func (u Usecase) GetCondominium(ctx context.Context, rctx requestcontext.RequestContext, condominiumID uint64) (condominiumentity.Condominium, error) {
	if u.Condominiums == nil {
		return condominiumentity.Condominium{}, interfaces.ErrUnavailable
	}
	return u.Condominiums.GetCondominium(ctx, rctx, condominiumID)
}

func (u Usecase) CreateCondominium(ctx context.Context, rctx requestcontext.RequestContext, in condominiumentity.Condominium) (condominiumentity.Condominium, error) {
	if u.Condominiums == nil {
		return condominiumentity.Condominium{}, interfaces.ErrUnavailable
	}
	if err := in.Validate(); err != nil {
		return condominiumentity.Condominium{}, interfaces.ErrInvalidArgument
	}
	return u.Condominiums.CreateCondominium(ctx, rctx, in)
}

func (u Usecase) UpdateCondominium(ctx context.Context, rctx requestcontext.RequestContext, condominiumID uint64, patch condominiumentity.Patch) (condominiumentity.Condominium, error) {
	if u.Condominiums == nil {
		return condominiumentity.Condominium{}, interfaces.ErrUnavailable
	}
	patch.Normalize()
	if err := patch.Validate(); err != nil {
		return condominiumentity.Condominium{}, interfaces.ErrInvalidArgument
	}
	return u.Condominiums.UpdateCondominium(ctx, rctx, condominiumID, patch)
}

func (u Usecase) DeleteCondominium(ctx context.Context, rctx requestcontext.RequestContext, condominiumID uint64) (bool, error) {
	if u.Condominiums == nil {
		return false, interfaces.ErrUnavailable
	}
	return u.Condominiums.DeleteCondominium(ctx, rctx, condominiumID)
}
