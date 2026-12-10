package loginlockout

import (
	"context"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	loginlockoutentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/login_lockout"
)

type Policy struct {
	Threshold          uint32
	WindowSeconds      uint32
	BaseLockoutSeconds uint32
	MaxLockoutSeconds  uint32
}

type Repository interface {
	GetState(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, ipAddress string, now time.Time) (loginlockoutentity.State, error)
	RegisterFailure(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, ipAddress string, now time.Time, policy Policy) (loginlockoutentity.State, bool, error)
	ClearState(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, ipAddress string) error
}
