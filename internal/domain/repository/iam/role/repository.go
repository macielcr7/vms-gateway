package role

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	roleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type Repository interface {
	ListRoles(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, status status.EntityStatus, delegatedAssignableOnly bool) ([]roleentity.Role, pagination.Meta, error)
	GetRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (roleentity.Role, error)
	CreateRole(ctx context.Context, rctx requestcontext.RequestContext, in roleentity.Role) (roleentity.Role, error)
	UpdateRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64, patch roleentity.RolePatch) (roleentity.Role, error)
	DeleteRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (bool, error)
}
