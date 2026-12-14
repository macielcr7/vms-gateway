package iam

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	externalidentityentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/external_identity"
	identityproviderentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	userentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	externalidentityrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/external_identity"
	identityproviderrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/identity_provider"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type identityProviderRepoSpy struct {
	getByKeyFn func(ctx context.Context, rctx requestcontext.RequestContext, providerKey string) (identityproviderentity.IdentityProvider, error)
	upsertFn   func(ctx context.Context, rctx requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (identityproviderentity.IdentityProvider, error)
}

func (s identityProviderRepoSpy) GetIdentityProviderByProviderKey(ctx context.Context, rctx requestcontext.RequestContext, providerKey string) (identityproviderentity.IdentityProvider, error) {
	if s.getByKeyFn != nil {
		return s.getByKeyFn(ctx, rctx, providerKey)
	}
	return identityproviderentity.IdentityProvider{}, nil
}

func (s identityProviderRepoSpy) ListIdentityProviders(context.Context, requestcontext.RequestContext) ([]identityproviderentity.IdentityProvider, error) {
	return nil, nil
}

func (s identityProviderRepoSpy) UpsertIdentityProvider(ctx context.Context, rctx requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (identityproviderentity.IdentityProvider, error) {
	if s.upsertFn != nil {
		return s.upsertFn(ctx, rctx, in)
	}
	return identityproviderentity.IdentityProvider{}, nil
}

type externalIdentityRepoSpy struct {
	getFn    func(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID uint64) (externalidentityentity.ExternalIdentity, error)
	rebindFn func(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID, userID, expectedUserID uint64) (externalidentityentity.ExternalIdentity, error)
	deleteFn func(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID, expectedUserID uint64) error
}

func (s externalIdentityRepoSpy) ListExternalIdentities(context.Context, requestcontext.RequestContext, pagination.Pagination, externalidentityrepo.ListFilter) ([]externalidentityentity.ExternalIdentity, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}

func (s externalIdentityRepoSpy) GetExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID uint64) (externalidentityentity.ExternalIdentity, error) {
	if s.getFn != nil {
		return s.getFn(ctx, rctx, externalIdentityID)
	}
	return externalidentityentity.ExternalIdentity{}, nil
}

func (s externalIdentityRepoSpy) GetExternalIdentityByProviderSubject(context.Context, requestcontext.RequestContext, uint64, string) (externalidentityentity.ExternalIdentity, error) {
	return externalidentityentity.ExternalIdentity{}, nil
}

func (s externalIdentityRepoSpy) GetExternalIdentityByProviderUser(context.Context, requestcontext.RequestContext, uint64, uint64) (externalidentityentity.ExternalIdentity, error) {
	return externalidentityentity.ExternalIdentity{}, interfaces.ErrNotFound
}

func (s externalIdentityRepoSpy) RebindExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID, userID, expectedUserID uint64) (externalidentityentity.ExternalIdentity, error) {
	if s.rebindFn != nil {
		return s.rebindFn(ctx, rctx, externalIdentityID, userID, expectedUserID)
	}
	return externalidentityentity.ExternalIdentity{}, nil
}

func (s externalIdentityRepoSpy) DeleteExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID, expectedUserID uint64) error {
	if s.deleteFn != nil {
		return s.deleteFn(ctx, rctx, externalIdentityID, expectedUserID)
	}
	return nil
}

func (s externalIdentityRepoSpy) UpsertExternalIdentity(context.Context, requestcontext.RequestContext, externalidentityrepo.UpsertInput) (externalidentityentity.ExternalIdentity, error) {
	return externalidentityentity.ExternalIdentity{}, nil
}

type ssoUserRepoSpy struct {
	getFn func(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (userentity.User, error)
}

func (s ssoUserRepoSpy) ListUsers(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, iamstatus.EntityStatus, bool) ([]userentity.User, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}

func (s ssoUserRepoSpy) GetUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (userentity.User, error) {
	if s.getFn != nil {
		return s.getFn(ctx, rctx, userID)
	}
	return userentity.User{}, nil
}

func (s ssoUserRepoSpy) CreateUser(context.Context, requestcontext.RequestContext, userentity.User, string) (userentity.User, error) {
	return userentity.User{}, nil
}

func (s ssoUserRepoSpy) UpdateUser(context.Context, requestcontext.RequestContext, uint64, userentity.UserPatch) (userentity.User, error) {
	return userentity.User{}, nil
}

func (s ssoUserRepoSpy) DeleteUser(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	return false, nil
}

func TestSSO_UpsertIdentityProvider_AuditsCreate(t *testing.T) {
	logs := &activityLogRepoSpy{}
	uc := Usecase{
		IdentityProviders: identityProviderRepoSpy{
			getByKeyFn: func(_ context.Context, _ requestcontext.RequestContext, providerKey string) (identityproviderentity.IdentityProvider, error) {
				return identityproviderentity.IdentityProvider{}, interfaces.ErrNotFound
			},
			upsertFn: func(_ context.Context, _ requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (identityproviderentity.IdentityProvider, error) {
				return identityproviderentity.IdentityProvider{
					ID:                3,
					ProviderKey:       in.ProviderKey,
					Name:              in.Name,
					Status:            in.Status,
					AllowEmailLinking: in.AllowEmailLinking,
				}, nil
			},
		},
		ActivityLogs: logs,
	}

	secret := "test-only"
	_, err := uc.UpsertIdentityProvider(context.Background(), requestcontext.RequestContext{UserID: 7}, identityproviderrepo.UpsertInput{
		CreateOnly: true, ClientID: "app", ClientSecret: &secret, Type: "oidc",
		IssuerURL: "https://issuer.example.org", RedirectURL: "https://admin.example.org/v1/auth/sso/azure-ad/callback",
		ProviderKey: "azure-ad",
		Name:        "Azure AD",
		Status:      iamstatus.EntityStatusActive,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(logs.inputs) != 1 {
		t.Fatalf("expected 1 audit log, got %d", len(logs.inputs))
	}
	if logs.inputs[0].Action != "iam.identity_provider.created" {
		t.Fatalf("action=%s", logs.inputs[0].Action)
	}
}

func TestSSO_DeleteExternalIdentity_AuditsAction(t *testing.T) {
	logs := &activityLogRepoSpy{}
	uc := Usecase{
		ExternalIdentities: externalIdentityRepoSpy{
			getFn: func(_ context.Context, _ requestcontext.RequestContext, externalIdentityID uint64) (externalidentityentity.ExternalIdentity, error) {
				return externalidentityentity.ExternalIdentity{
					ID:              externalIdentityID,
					ProviderKey:     "azure-ad",
					UserID:          11,
					ExternalEmail:   "operator@example.com",
					ExternalSubject: "sub-1",
				}, nil
			},
			deleteFn: func(_ context.Context, _ requestcontext.RequestContext, externalIdentityID, expectedUserID uint64) error {
				if externalIdentityID != 8 || expectedUserID != 11 {
					t.Fatalf("delete should compare the authorized owner, got binding %d and owner %d", externalIdentityID, expectedUserID)
				}
				return nil
			},
		},
		Users: ssoUserRepoSpy{getFn: func(_ context.Context, _ requestcontext.RequestContext, userID uint64) (userentity.User, error) {
			return userentity.User{ID: userID, RoleID: 7, Status: iamstatus.EntityStatusActive}, nil
		}},
		Roles:           roleRepoSpy{},
		RolePermissions: newFullAccessRolePermissionsSpy(),
		ActivityLogs:    logs,
	}

	if err := uc.DeleteExternalIdentity(context.Background(), requestcontext.RequestContext{UserID: 5, RoleID: 99}, 8); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(logs.inputs) != 1 {
		t.Fatalf("expected 1 audit log, got %d", len(logs.inputs))
	}
	if logs.inputs[0].Action != "iam.external_identity.deleted" {
		t.Fatalf("action=%s", logs.inputs[0].Action)
	}
}

func TestSSO_RebindExternalIdentity_AuditsAction(t *testing.T) {
	logs := &activityLogRepoSpy{}
	uc := Usecase{
		ExternalIdentities: externalIdentityRepoSpy{
			getFn: func(_ context.Context, _ requestcontext.RequestContext, externalIdentityID uint64) (externalidentityentity.ExternalIdentity, error) {
				return externalidentityentity.ExternalIdentity{
					ID:                 externalIdentityID,
					IdentityProviderID: 4,
					ProviderKey:        "okta",
					UserID:             10,
					ExternalEmail:      "agent@example.com",
					ExternalSubject:    "sub-2",
				}, nil
			},
			rebindFn: func(_ context.Context, _ requestcontext.RequestContext, externalIdentityID, userID, expectedUserID uint64) (externalidentityentity.ExternalIdentity, error) {
				if externalIdentityID != 8 || userID != 12 || expectedUserID != 10 {
					t.Fatalf("rebind should compare the authorized owner, got binding %d, destination %d and owner %d", externalIdentityID, userID, expectedUserID)
				}
				return externalidentityentity.ExternalIdentity{
					ID:              externalIdentityID,
					ProviderKey:     "okta",
					UserID:          userID,
					ExternalEmail:   "agent@example.com",
					ExternalSubject: "sub-2",
				}, nil
			},
		},
		Users: ssoUserRepoSpy{
			getFn: func(_ context.Context, _ requestcontext.RequestContext, userID uint64) (userentity.User, error) {
				return userentity.User{ID: userID, RoleID: 7, Status: iamstatus.EntityStatusActive}, nil
			},
		},
		Roles:           roleRepoSpy{},
		RolePermissions: newFullAccessRolePermissionsSpy(),
		ActivityLogs:    logs,
	}

	_, err := uc.RebindExternalIdentity(context.Background(), requestcontext.RequestContext{UserID: 99, RoleID: 99}, 8, 12)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(logs.inputs) != 1 {
		t.Fatalf("expected 1 audit log, got %d", len(logs.inputs))
	}
	if logs.inputs[0].Action != "iam.external_identity.rebound" {
		t.Fatalf("action=%s", logs.inputs[0].Action)
	}
}
