package iam

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/permission"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

func (u Usecase) ListPermissions(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, status status.EntityStatus) ([]permission.Permission, pagination.Meta, error) {
	if u.Permissions == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	return u.Permissions.ListPermissions(ctx, rctx, p, status)
}

func (u Usecase) GetPermission(ctx context.Context, rctx requestcontext.RequestContext, permissionID uint64) (permission.Permission, error) {
	if u.Permissions == nil {
		return permission.Permission{}, interfaces.ErrUnavailable
	}
	return u.Permissions.GetPermission(ctx, rctx, permissionID)
}

func (u Usecase) CreatePermission(ctx context.Context, rctx requestcontext.RequestContext, in permission.Permission) (permission.Permission, error) {
	if u.Permissions == nil {
		return permission.Permission{}, interfaces.ErrUnavailable
	}
	if err := in.Validate(); err != nil {
		return permission.Permission{}, interfaces.ErrInvalidArgument
	}
	return u.Permissions.CreatePermission(ctx, rctx, in)
}

func (u Usecase) UpdatePermission(ctx context.Context, rctx requestcontext.RequestContext, permissionID uint64, patch permission.PermissionPatch) (permission.Permission, error) {
	if u.Permissions == nil {
		return permission.Permission{}, interfaces.ErrUnavailable
	}

	affectedRoleIDs, preciseRoleLookup := u.listAffectedRoleIDsForPermission(ctx, rctx, permissionID)

	updated, err := u.Permissions.UpdatePermission(ctx, rctx, permissionID, patch)
	if err != nil {
		return permission.Permission{}, err
	}

	if preciseRoleLookup {
		u.invalidateRBACRoles(affectedRoleIDs...)
	} else {
		u.invalidateAllRBAC()
	}

	return updated, nil
}

func (u Usecase) DeletePermission(ctx context.Context, rctx requestcontext.RequestContext, permissionID uint64) (bool, error) {
	if u.Permissions == nil {
		return false, interfaces.ErrUnavailable
	}

	affectedRoleIDs, preciseRoleLookup := u.listAffectedRoleIDsForPermission(ctx, rctx, permissionID)

	deleted, err := u.Permissions.DeletePermission(ctx, rctx, permissionID)
	if err != nil {
		return false, err
	}

	if preciseRoleLookup {
		u.invalidateRBACRoles(affectedRoleIDs...)
	} else {
		u.invalidateAllRBAC()
	}

	return deleted, nil
}
