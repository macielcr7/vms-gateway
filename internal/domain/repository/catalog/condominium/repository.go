package condominium

import (
	"context"

	condominiumentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/condominium"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type Repository interface {
	ListCondominiums(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, status condominiumentity.Status) ([]condominiumentity.Condominium, pagination.Meta, error)
	GetCondominium(ctx context.Context, rctx requestcontext.RequestContext, condominiumID uint64) (condominiumentity.Condominium, error)
	CreateCondominium(ctx context.Context, rctx requestcontext.RequestContext, in condominiumentity.Condominium) (condominiumentity.Condominium, error)
	UpdateCondominium(ctx context.Context, rctx requestcontext.RequestContext, condominiumID uint64, patch condominiumentity.Patch) (condominiumentity.Condominium, error)
	DeleteCondominium(ctx context.Context, rctx requestcontext.RequestContext, condominiumID uint64) (bool, error)
}
