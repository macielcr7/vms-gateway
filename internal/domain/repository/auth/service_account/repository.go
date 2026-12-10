package service_account

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	authserviceaccount "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/auth_service_account"
)

type Repository interface {
	AuthenticateServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, clientID, clientSecret string) (authserviceaccount.AuthServiceAccount, error)
}
