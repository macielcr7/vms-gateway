package grpcdb

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	authserviceaccount "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/auth_service_account"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) AuthenticateServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, clientID, clientSecret string) (authserviceaccount.AuthServiceAccount, error) {
	resp, err := r.client.Auth.AuthenticateServiceAccount(ctx, &authpb.AuthenticateServiceAccountRequest{
		Context:      grpcdbshared.ToCommonRequestContext(rctx),
		ClientId:     clientID,
		ClientSecret: clientSecret,
	})
	if err != nil {
		return authserviceaccount.AuthServiceAccount{}, grpcdbshared.MapGRPCError(err)
	}
	return authserviceaccount.AuthServiceAccount{
		ServiceAccountID: resp.GetServiceAccountId(),
		ClientID:         resp.GetClientId(),
		RoleID:           resp.GetRoleId(),
	}, nil
}
