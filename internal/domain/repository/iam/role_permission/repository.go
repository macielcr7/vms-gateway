package rolepermission

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	rolepermissionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role_permission"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type Repository interface {
	ListRolePermissions(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, roleID uint64, permissionID uint64) ([]rolepermissionentity.RolePermission, pagination.Meta, error)
	GetRolePermission(ctx context.Context, rctx requestcontext.RequestContext, rolePermissionID uint64) (rolepermissionentity.RolePermission, error)
	CreateRolePermission(ctx context.Context, rctx requestcontext.RequestContext, roleID, permissionID, grantedBy uint64) (rolepermissionentity.RolePermission, error)
	UpdateRolePermission(ctx context.Context, rctx requestcontext.RequestContext, rolePermissionID uint64, patch rolepermissionentity.RolePermissionPatch) (rolepermissionentity.RolePermission, error)
	DeleteRolePermission(ctx context.Context, rctx requestcontext.RequestContext, rolePermissionID uint64) (bool, error)

	ListPermissionsForRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (map[string]struct{}, error)
}
