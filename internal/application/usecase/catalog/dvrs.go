package catalog

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

func (u Usecase) ListDvrs(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, status dvr.DvrStatus, manufacturer string) ([]dvr.Dvr, pagination.Meta, error) {
	if u.Dvrs == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	if manufacturer != "" {
		manufacturer = dvr.NormalizeManufacturer(manufacturer)
		if !dvr.IsSupportedManufacturer(manufacturer) {
			return nil, pagination.Meta{}, interfaces.ErrInvalidArgument
		}
	}
	return u.Dvrs.ListDvrs(ctx, rctx, p, status, manufacturer)
}

func (u Usecase) GetDvr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) (dvr.Dvr, error) {
	if u.Dvrs == nil {
		return dvr.Dvr{}, interfaces.ErrUnavailable
	}
	return u.Dvrs.GetDvr(ctx, rctx, dvrID)
}

func (u Usecase) CreateDvr(ctx context.Context, rctx requestcontext.RequestContext, in dvr.Dvr, password string) (dvr.Dvr, error) {
	if u.Dvrs == nil {
		return dvr.Dvr{}, interfaces.ErrUnavailable
	}
	if err := in.Validate(); err != nil {
		return dvr.Dvr{}, interfaces.ErrInvalidArgument
	}
	return u.Dvrs.CreateDvr(ctx, rctx, in, password)
}

func (u Usecase) UpdateDvr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64, patch dvr.DvrPatch) (dvr.Dvr, error) {
	if u.Dvrs == nil {
		return dvr.Dvr{}, interfaces.ErrUnavailable
	}
	patch.Normalize()
	if err := patch.Validate(); err != nil {
		return dvr.Dvr{}, interfaces.ErrInvalidArgument
	}
	return u.Dvrs.UpdateDvr(ctx, rctx, dvrID, patch)
}

func (u Usecase) DeleteDvr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) (bool, error) {
	if u.Dvrs == nil {
		return false, interfaces.ErrUnavailable
	}
	return u.Dvrs.DeleteDvr(ctx, rctx, dvrID)
}
