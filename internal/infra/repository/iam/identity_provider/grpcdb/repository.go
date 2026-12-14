package grpcdb

import (
	"context"
	"fmt"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	identityprovider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	identityproviderrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/identity_provider"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Repository struct {
	client *grpcdbshared.Client
}

var _ identityproviderrepo.ConnectionTestRecorder = (*Repository)(nil)

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) GetIdentityProviderByProviderKey(ctx context.Context, rctx requestcontext.RequestContext, providerKey string) (identityprovider.IdentityProvider, error) {
	resp, err := r.client.IAM.GetIdentityProviderByProviderKey(ctx, &iampb.GetIdentityProviderByProviderKeyRequest{
		Context:     grpcdbshared.ToCommonRequestContext(rctx),
		ProviderKey: providerKey,
	})
	if err != nil {
		return identityprovider.IdentityProvider{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetIdentityProvider() == nil {
		return identityprovider.IdentityProvider{}, fmt.Errorf("missing identity provider in response")
	}
	return toDomainIdentityProvider(resp.GetIdentityProvider()), nil
}

func (r *Repository) ListIdentityProviders(ctx context.Context, rctx requestcontext.RequestContext) ([]identityprovider.IdentityProvider, error) {
	resp, err := r.client.IAM.ListIdentityProviders(ctx, &iampb.ListIdentityProvidersRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
	})
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}
	items := make([]identityprovider.IdentityProvider, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		items = append(items, toDomainIdentityProvider(item))
	}
	return items, nil
}

func (r *Repository) UpsertIdentityProvider(ctx context.Context, rctx requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (identityprovider.IdentityProvider, error) {
	req := &iampb.UpsertIdentityProviderRequest{
		CreateOnly:                    in.CreateOnly,
		UpdateOnly:                    in.UpdateOnly,
		Context:                       grpcdbshared.ToCommonRequestContext(rctx),
		ProviderKey:                   in.ProviderKey,
		Name:                          in.Name,
		ProviderType:                  in.Type,
		IssuerUrl:                     in.IssuerURL,
		ClientId:                      in.ClientID,
		RedirectUrl:                   in.RedirectURL,
		Scopes:                        in.Scopes,
		AllowEmailLinking:             in.AllowEmailLinking,
		AllowedEmailDomains:           in.AllowedEmailDomains,
		RequiredClaims:                toProtoIdentityProviderRequiredClaims(in.RequiredClaims),
		SyncEmail:                     in.SyncEmail,
		SyncFullName:                  in.SyncFullName,
		SyncRole:                      in.SyncRole,
		DepartmentClaimKey:            in.DepartmentClaimKey,
		Status:                        grpcdbshared.ToIamEntityStatus(in.Status),
		RoleClaimKey:                  in.RoleClaimKey,
		DefaultRoleId:                 in.DefaultRoleID,
		RoleMappings:                  toProtoIdentityProviderRoleMappings(in.RoleMappings),
		ApplyEmailLinkingPolicy:       in.ApplyEmailLinkingPolicy,
		ApplyAllowedEmailDomainPolicy: in.ApplyAllowedEmailDomainPolicy,
		ApplyRequiredClaimsPolicy:     in.ApplyRequiredClaimsPolicy,
		ApplyProfileSyncPolicy:        in.ApplyProfileSyncPolicy,
		ApplyRoleMappingConfig:        in.ApplyRoleMappingConfig,
	}
	if in.ClientSecret != nil {
		req.ClientSecret = in.ClientSecret
	}
	resp, err := r.client.IAM.UpsertIdentityProvider(ctx, req)
	if err != nil {
		return identityprovider.IdentityProvider{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetIdentityProvider() == nil {
		return identityprovider.IdentityProvider{}, fmt.Errorf("missing identity provider in response")
	}
	return toDomainIdentityProvider(resp.GetIdentityProvider()), nil
}

// RecordConnectionTest stores the result of testing a provider's saved connection.
func (r *Repository) RecordConnectionTest(ctx context.Context, rctx requestcontext.RequestContext, providerKey string, testedAt time.Time, success bool, message string) error {
	_, err := r.client.IAM.RecordIdentityProviderConnectionTest(ctx, &iampb.RecordIdentityProviderConnectionTestRequest{
		Context:     grpcdbshared.ToCommonRequestContext(rctx),
		ProviderKey: providerKey,
		TestedAt:    timestamppb.New(testedAt),
		Success:     success,
		Message:     message,
	})
	return grpcdbshared.MapGRPCError(err)
}

func toDomainIdentityProvider(item *iampb.IdentityProvider) identityprovider.IdentityProvider {
	if item == nil {
		return identityprovider.IdentityProvider{}
	}
	return identityprovider.IdentityProvider{
		ID:                    item.GetId(),
		ProviderKey:           item.GetProviderKey(),
		Name:                  item.GetName(),
		Type:                  item.GetProviderType(),
		IssuerURL:             item.GetIssuerUrl(),
		ClientID:              item.GetClientId(),
		ClientSecret:          item.GetClientSecret(),
		RedirectURL:           item.GetRedirectUrl(),
		Scopes:                item.GetScopes(),
		AllowEmailLinking:     item.GetAllowEmailLinking(),
		AllowedEmailDomains:   item.GetAllowedEmailDomains(),
		RequiredClaims:        toDomainIdentityProviderRequiredClaims(item.GetRequiredClaims()),
		SyncEmail:             item.GetSyncEmail(),
		SyncFullName:          item.GetSyncFullName(),
		SyncRole:              item.GetSyncRole(),
		DepartmentClaimKey:    item.GetDepartmentClaimKey(),
		RoleClaimKey:          item.GetRoleClaimKey(),
		DefaultRoleID:         item.GetDefaultRoleId(),
		RoleMappings:          toDomainIdentityProviderRoleMappings(item.GetRoleMappings()),
		Status:                grpcdbshared.ToPortsEntityStatus(item.GetStatus()),
		MetadataOnly:          item.GetMetadataOnly(),
		LastTestAt:            grpcdbshared.TsToTime(item.GetLastTestAt()),
		LastTestSuccess:       item.GetLastTestSuccess(),
		LastTestMessage:       item.GetLastTestMessage(),
		CredentialUnavailable: item.GetCredentialUnavailable(),
		CreatedAt:             grpcdbshared.TsToTime(item.GetCreatedAt()),
		UpdatedAt:             grpcdbshared.TsToTime(item.GetUpdatedAt()),
	}
}

func toProtoIdentityProviderRoleMappings(items []identityprovider.RoleClaimMapping) []*iampb.IdentityProviderRoleMapping {
	if len(items) == 0 {
		return nil
	}
	out := make([]*iampb.IdentityProviderRoleMapping, 0, len(items))
	for _, item := range items {
		out = append(out, &iampb.IdentityProviderRoleMapping{
			ClaimValue: item.ClaimValue,
			RoleId:     item.RoleID,
		})
	}
	return out
}

func toProtoIdentityProviderRequiredClaims(items []identityprovider.RequiredClaim) []*iampb.IdentityProviderRequiredClaim {
	if len(items) == 0 {
		return nil
	}
	out := make([]*iampb.IdentityProviderRequiredClaim, 0, len(items))
	for _, item := range items {
		out = append(out, &iampb.IdentityProviderRequiredClaim{
			ClaimKey:      item.ClaimKey,
			AllowedValues: item.AllowedValues,
		})
	}
	return out
}

func toDomainIdentityProviderRoleMappings(items []*iampb.IdentityProviderRoleMapping) []identityprovider.RoleClaimMapping {
	if len(items) == 0 {
		return nil
	}
	out := make([]identityprovider.RoleClaimMapping, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		out = append(out, identityprovider.RoleClaimMapping{
			ClaimValue: item.GetClaimValue(),
			RoleID:     item.GetRoleId(),
		})
	}
	return out
}

func toDomainIdentityProviderRequiredClaims(items []*iampb.IdentityProviderRequiredClaim) []identityprovider.RequiredClaim {
	if len(items) == 0 {
		return nil
	}
	out := make([]identityprovider.RequiredClaim, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		out = append(out, identityprovider.RequiredClaim{
			ClaimKey:      item.GetClaimKey(),
			AllowedValues: item.GetAllowedValues(),
		})
	}
	return out
}
