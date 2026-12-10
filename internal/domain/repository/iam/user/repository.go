package user

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	userentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type Repository interface {
	ListUsers(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, roleID uint64, status status.EntityStatus, delegatedAssignableOnly bool) ([]userentity.User, pagination.Meta, error)
	GetUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (userentity.User, error)
	CreateUser(ctx context.Context, rctx requestcontext.RequestContext, in userentity.User, password string) (userentity.User, error)
	UpdateUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64, patch userentity.UserPatch) (userentity.User, error)
	DeleteUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (bool, error)
}
