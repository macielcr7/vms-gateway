package grpcdb

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/auth_user"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) AuthenticateUser(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, password string) (authuser.AuthUser, error) {
	resp, err := r.client.Auth.AuthenticateUser(ctx, &authpb.AuthenticateUserRequest{
		Context:         grpcdbshared.ToCommonRequestContext(rctx),
		UsernameOrEmail: usernameOrEmail,
		Password:        password,
	})
	if err != nil {
		return authuser.AuthUser{}, grpcdbshared.MapGRPCError(err)
	}
	return authuser.AuthUser{
		UserID:              resp.GetUserId(),
		RoleID:              resp.GetRoleId(),
		CondominiumID:       resp.GetCondominiumId(),
		ForcePasswordChange: resp.GetForcePasswordChange(),
		AuthGeneration:      resp.GetAuthGeneration(),
	}, nil
}
