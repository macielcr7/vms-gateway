package permission

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	permissionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/permission"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type Repository interface {
	ListPermissions(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, status status.EntityStatus) ([]permissionentity.Permission, pagination.Meta, error)
	GetPermission(ctx context.Context, rctx requestcontext.RequestContext, permissionID uint64) (permissionentity.Permission, error)
	CreatePermission(ctx context.Context, rctx requestcontext.RequestContext, in permissionentity.Permission) (permissionentity.Permission, error)
	UpdatePermission(ctx context.Context, rctx requestcontext.RequestContext, permissionID uint64, patch permissionentity.PermissionPatch) (permissionentity.Permission, error)
	DeletePermission(ctx context.Context, rctx requestcontext.RequestContext, permissionID uint64) (bool, error)
}
