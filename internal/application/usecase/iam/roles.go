package iam

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

func (u Usecase) ListRoles(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, status status.EntityStatus) ([]role.Role, pagination.Meta, error) {
	if u.Roles == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	scope, err := u.loadDelegatedAdminScope(ctx, rctx)
	if err != nil {
		return nil, pagination.Meta{}, err
	}
	return u.Roles.ListRoles(ctx, rctx, p, status, scope.restricted)
}

func (u Usecase) GetRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (role.Role, error) {
	if u.Roles == nil {
		return role.Role{}, interfaces.ErrUnavailable
	}
	item, err := u.Roles.GetRole(ctx, rctx, roleID)
	if err != nil {
		return role.Role{}, err
	}
	scope, err := u.loadDelegatedAdminScope(ctx, rctx)
	if err != nil {
		return role.Role{}, err
	}
	if scope.restricted && !item.DelegatedAssignable {
		return role.Role{}, interfaces.ErrForbidden
	}
	return item, nil
}

func (u Usecase) CreateRole(ctx context.Context, rctx requestcontext.RequestContext, in role.Role) (role.Role, error) {
	if u.Roles == nil {
		return role.Role{}, interfaces.ErrUnavailable
	}
	if err := in.Validate(); err != nil {
		return role.Role{}, interfaces.ErrInvalidArgument
	}
	return u.Roles.CreateRole(ctx, rctx, in)
}

func (u Usecase) UpdateRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64, patch role.RolePatch) (role.Role, error) {
	if u.Roles == nil {
		return role.Role{}, interfaces.ErrUnavailable
	}
	return u.Roles.UpdateRole(ctx, rctx, roleID, patch)
}

func (u Usecase) DeleteRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (bool, error) {
	if u.Roles == nil {
		return false, interfaces.ErrUnavailable
	}
	return u.Roles.DeleteRole(ctx, rctx, roleID)
}
