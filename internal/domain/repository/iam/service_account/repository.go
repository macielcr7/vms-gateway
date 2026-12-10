package service_account

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	serviceaccountentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/service_account"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type Repository interface {
	ListServiceAccounts(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, roleID uint64, status status.EntityStatus, delegatedAssignableOnly bool) ([]serviceaccountentity.ServiceAccount, pagination.Meta, error)
	GetServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64) (serviceaccountentity.ServiceAccount, error)
	CreateServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, in serviceaccountentity.ServiceAccount, clientSecret string) (serviceaccountentity.ServiceAccount, error)
	UpdateServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64, patch serviceaccountentity.Patch) (serviceaccountentity.ServiceAccount, error)
	DeleteServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64) (bool, error)
	RotateServiceAccountSecret(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64, clientSecret string) (serviceaccountentity.ServiceAccount, error)
}
