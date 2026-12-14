package external_identity

import (
	"context"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	externalidentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/external_identity"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type ListFilter struct {
	IdentityProviderID      uint64
	Query                   string
	DelegatedAssignableOnly bool
}

type UpsertInput struct {
	CreateOnly                 bool
	ExpectedExternalIdentityID uint64
	ExpectedIssuer             string
	IdentityProviderID         uint64
	UserID                     uint64
	ExternalSubject            string
	ExternalEmail              string
	ExternalName               string
	LastLoginAt                time.Time
}

type Repository interface {
	ListExternalIdentities(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, filter ListFilter) ([]externalidentity.ExternalIdentity, pagination.Meta, error)
	GetExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID uint64) (externalidentity.ExternalIdentity, error)
	GetExternalIdentityByProviderSubject(ctx context.Context, rctx requestcontext.RequestContext, identityProviderID uint64, subject string) (externalidentity.ExternalIdentity, error)
	GetExternalIdentityByProviderUser(ctx context.Context, rctx requestcontext.RequestContext, identityProviderID, userID uint64) (externalidentity.ExternalIdentity, error)
	RebindExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID, userID, expectedUserID uint64) (externalidentity.ExternalIdentity, error)
	DeleteExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID, expectedUserID uint64) error
	UpsertExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, in UpsertInput) (externalidentity.ExternalIdentity, error)
}
