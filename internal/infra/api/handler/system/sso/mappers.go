package sso

import (
	"strings"

	externalidentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/external_identity"
	identityprovider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	sharedhandler "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func toOpenAPIIdentityProvider(item identityprovider.IdentityProvider, runtimeEnabled bool) openapi.SystemSsoIdentityProvider {
	roleClaimKey := stringPtrIfNonEmpty(item.RoleClaimKey)
	roleMappings := toOpenAPIIdentityProviderRoleMappings(item.RoleMappings)
	return openapi.SystemSsoIdentityProvider{
		Id:                  int64PtrIfNonZero(item.ID),
		ProviderKey:         item.ProviderKey,
		Name:                item.Name,
		ProviderType:        item.Type,
		IssuerUrl:           item.IssuerURL,
		ClientId:            item.ClientID,
		RedirectUrl:         item.RedirectURL,
		Scopes:              item.Scopes,
		AllowEmailLinking:   item.AllowEmailLinking,
		AllowedEmailDomains: item.AllowedEmailDomains,
		RequiredClaims:      toOpenAPIIdentityProviderRequiredClaims(item.RequiredClaims),
		SyncEmail:           item.SyncEmail,
		SyncFullName:        item.SyncFullName,
		SyncRole:            item.SyncRole,
		DepartmentClaimKey:  stringPtrIfNonEmpty(item.DepartmentClaimKey),
		HasClientSecret:     item.ClientSecret != "",
		Status:              openapi.SystemSsoIdentityProviderStatus(item.Status),
		RuntimeEnabled:      runtimeEnabled,
		RoleClaimKey:        roleClaimKey,
		DefaultRoleId:       int64PtrIfNonZero(item.DefaultRoleID),
		RoleMappings:        roleMappings,
	}
}

func toOpenAPIIdentityProviderRequiredClaims(items []identityprovider.RequiredClaim) []openapi.SystemSsoIdentityProviderRequiredClaim {
	if len(items) == 0 {
		return []openapi.SystemSsoIdentityProviderRequiredClaim{}
	}
	out := make([]openapi.SystemSsoIdentityProviderRequiredClaim, 0, len(items))
	for _, item := range items {
		out = append(out, openapi.SystemSsoIdentityProviderRequiredClaim{
			ClaimKey:      item.ClaimKey,
			AllowedValues: item.AllowedValues,
		})
	}
	return out
}

func toOpenAPIIdentityProviderRoleMappings(items []identityprovider.RoleClaimMapping) *[]openapi.SystemSsoIdentityProviderRoleMapping {
	if len(items) == 0 {
		return nil
	}
	out := make([]openapi.SystemSsoIdentityProviderRoleMapping, 0, len(items))
	for _, item := range items {
		out = append(out, openapi.SystemSsoIdentityProviderRoleMapping{
			ClaimValue: item.ClaimValue,
			RoleId:     int64(item.RoleID),
		})
	}
	return &out
}

func toOpenAPIExternalIdentity(item externalidentity.ExternalIdentity) openapi.SystemSsoExternalIdentity {
	return openapi.SystemSsoExternalIdentity{
		Id:                 int64(item.ID),
		IdentityProviderId: int64(item.IdentityProviderID),
		UserId:             int64(item.UserID),
		ExternalSubject:    item.ExternalSubject,
		ExternalEmail:      sharedhandler.StringPtrIfNonEmpty(item.ExternalEmail),
		ExternalName:       sharedhandler.StringPtrIfNonEmpty(item.ExternalName),
		ProviderKey:        item.ProviderKey,
		ProviderName:       item.ProviderName,
		UserEmail:          item.UserEmail,
		UserFullName:       sharedhandler.StringPtrIfNonEmpty(item.UserFullName),
		UserStatus:         openapi.SystemSsoExternalIdentityUserStatus(item.UserStatus),
		LastLoginAt:        sharedhandler.TimePtrIfNonZero(item.LastLoginAt),
		CreatedAt:          item.CreatedAt,
		UpdatedAt:          item.UpdatedAt,
	}
}

func int64PtrIfNonZero(v uint64) *int64 {
	if v == 0 {
		return nil
	}
	value := int64(v)
	return &value
}

func stringPtrIfNonEmpty(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}
