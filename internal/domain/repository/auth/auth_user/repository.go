package authuser

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	authuserentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/auth_user"
)

type Repository interface {
	AuthenticateUser(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, password string) (authuserentity.AuthUser, error)
}
