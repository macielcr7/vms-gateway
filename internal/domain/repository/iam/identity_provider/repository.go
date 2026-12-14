package identity_provider

import (
	"context"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	identityprovider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
)

type UpsertInput struct {
	CreateOnly                    bool
	UpdateOnly                    bool
	ProviderKey                   string
	Name                          string
	Type                          string
	IssuerURL                     string
	ClientID                      string
	ClientSecret                  *string
	RedirectURL                   string
	Scopes                        []string
	AllowEmailLinking             bool
	AllowedEmailDomains           []string
	RequiredClaims                []identityprovider.RequiredClaim
	SyncEmail                     bool
	SyncFullName                  bool
	SyncRole                      bool
	DepartmentClaimKey            string
	RoleClaimKey                  string
	DefaultRoleID                 uint64
	RoleMappings                  []identityprovider.RoleClaimMapping
	ApplyEmailLinkingPolicy       bool
	ApplyAllowedEmailDomainPolicy bool
	ApplyRequiredClaimsPolicy     bool
	ApplyProfileSyncPolicy        bool
	ApplyRoleMappingConfig        bool
	Status                        iamstatus.EntityStatus
}

// ConnectionTestRecorder stores the result of testing a provider's saved connection.
type ConnectionTestRecorder interface {
	RecordConnectionTest(ctx context.Context, rctx requestcontext.RequestContext, providerKey string, testedAt time.Time, success bool, message string) error
}

type Repository interface {
	GetIdentityProviderByProviderKey(ctx context.Context, rctx requestcontext.RequestContext, providerKey string) (identityprovider.IdentityProvider, error)
	ListIdentityProviders(ctx context.Context, rctx requestcontext.RequestContext) ([]identityprovider.IdentityProvider, error)
	UpsertIdentityProvider(ctx context.Context, rctx requestcontext.RequestContext, in UpsertInput) (identityprovider.IdentityProvider, error)
}
