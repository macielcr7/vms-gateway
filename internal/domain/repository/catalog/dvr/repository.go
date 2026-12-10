package dvr

import (
	"context"

	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type Repository interface {
	ListDvrs(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, status dvrentity.DvrStatus, manufacturer string) ([]dvrentity.Dvr, pagination.Meta, error)
	GetDvr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) (dvrentity.Dvr, error)
	CreateDvr(ctx context.Context, rctx requestcontext.RequestContext, in dvrentity.Dvr, password string) (dvrentity.Dvr, error)
	UpdateDvr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64, patch dvrentity.DvrPatch) (dvrentity.Dvr, error)
	DeleteDvr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) (bool, error)

	GetDvrRuntime(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) (dvrentity.Dvr, error)
}
