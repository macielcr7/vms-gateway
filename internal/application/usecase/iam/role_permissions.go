package iam

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role_permission"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

func (u Usecase) ListRolePermissions(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, roleID uint64, permissionID uint64) ([]rolepermission.RolePermission, pagination.Meta, error) {
	if u.RolePermissions == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	return u.RolePermissions.ListRolePermissions(ctx, rctx, p, roleID, permissionID)
}

func (u Usecase) GetRolePermission(ctx context.Context, rctx requestcontext.RequestContext, rolePermissionID uint64) (rolepermission.RolePermission, error) {
	if u.RolePermissions == nil {
		return rolepermission.RolePermission{}, interfaces.ErrUnavailable
	}
	return u.RolePermissions.GetRolePermission(ctx, rctx, rolePermissionID)
}

func (u Usecase) CreateRolePermission(ctx context.Context, rctx requestcontext.RequestContext, roleID, permissionID, grantedBy uint64) (rolepermission.RolePermission, error) {
	if u.RolePermissions == nil {
		return rolepermission.RolePermission{}, interfaces.ErrUnavailable
	}
	in := rolepermission.RolePermission{RoleID: roleID, PermissionID: permissionID, GrantedBy: grantedBy}
	if err := in.Validate(); err != nil {
		return rolepermission.RolePermission{}, interfaces.ErrInvalidArgument
	}

	created, err := u.RolePermissions.CreateRolePermission(ctx, rctx, roleID, permissionID, grantedBy)
	if err != nil {
		return rolepermission.RolePermission{}, err
	}

	u.invalidateRBACRoles(created.RoleID)
	return created, nil
}

func (u Usecase) UpdateRolePermission(ctx context.Context, rctx requestcontext.RequestContext, rolePermissionID uint64, patch rolepermission.RolePermissionPatch) (rolepermission.RolePermission, error) {
	if u.RolePermissions == nil {
		return rolepermission.RolePermission{}, interfaces.ErrUnavailable
	}

	current, lookupErr := u.RolePermissions.GetRolePermission(ctx, rctx, rolePermissionID)

	updated, err := u.RolePermissions.UpdateRolePermission(ctx, rctx, rolePermissionID, patch)
	if err != nil {
		return rolepermission.RolePermission{}, err
	}

	if lookupErr == nil {
		u.invalidateRBACRoles(current.RoleID, updated.RoleID)
	} else {
		u.invalidateAllRBAC()
	}

	return updated, nil
}

func (u Usecase) DeleteRolePermission(ctx context.Context, rctx requestcontext.RequestContext, rolePermissionID uint64) (bool, error) {
	if u.RolePermissions == nil {
		return false, interfaces.ErrUnavailable
	}

	current, lookupErr := u.RolePermissions.GetRolePermission(ctx, rctx, rolePermissionID)

	deleted, err := u.RolePermissions.DeleteRolePermission(ctx, rctx, rolePermissionID)
	if err != nil {
		return false, err
	}

	if lookupErr == nil {
		u.invalidateRBACRoles(current.RoleID)
	} else {
		u.invalidateAllRBAC()
	}

	return deleted, nil
}
