package config

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

type Repository interface {
	GetValue(ctx context.Context, rctx requestcontext.RequestContext, key string) (string, error)
	SetValue(ctx context.Context, rctx requestcontext.RequestContext, key string, value string) (string, error)
}
