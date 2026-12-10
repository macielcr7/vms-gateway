package grpcdb

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) GetValue(ctx context.Context, rctx requestcontext.RequestContext, key string) (string, error) {
	resp, err := r.client.System.GetSystemConfigValue(ctx, &systempb.GetSystemConfigValueRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Key:     key,
	})
	if err != nil {
		return "", grpcdbshared.MapGRPCError(err)
	}
	return resp.GetValue(), nil
}

func (r *Repository) SetValue(ctx context.Context, rctx requestcontext.RequestContext, key string, value string) (string, error) {
	resp, err := r.client.System.SetSystemConfigValue(ctx, &systempb.SetSystemConfigValueRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Key:     key,
		Value:   value,
	})
	if err != nil {
		return "", grpcdbshared.MapGRPCError(err)
	}
	return resp.GetValue(), nil
}
