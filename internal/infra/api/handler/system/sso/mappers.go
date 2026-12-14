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
	source := openapi.SystemSsoIdentityProviderSourceDatabase
	if item.MetadataOnly || item.ID == 0 {
		source = openapi.SystemSsoIdentityProviderSourceEnvironment
	}
	var testSuccess *bool
	if !item.LastTestAt.IsZero() {
		testSuccess = &item.LastTestSuccess
	}
	return openapi.SystemSsoIdentityProvider{
		Source:                source,
		LastTestAt:            sharedhandler.TimePtrIfNonZero(item.LastTestAt),
		LastTestSuccess:       testSuccess,
		LastTestMessage:       stringPtrIfNonEmpty(item.LastTestMessage),
		Id:                    int64PtrIfNonZero(item.ID),
		ProviderKey:           item.ProviderKey,
		Name:                  item.Name,
		ProviderType:          item.Type,
		IssuerUrl:             item.IssuerURL,
		ClientId:              item.ClientID,
		RedirectUrl:           item.RedirectURL,
		Scopes:                append([]string{}, item.Scopes...),
		AllowEmailLinking:     item.AllowEmailLinking,
		AllowedEmailDomains:   append([]string{}, item.AllowedEmailDomains...),
		RequiredClaims:        toOpenAPIIdentityProviderRequiredClaims(item.RequiredClaims),
		SyncEmail:             item.SyncEmail,
		SyncFullName:          item.SyncFullName,
		SyncRole:              item.SyncRole,
		DepartmentClaimKey:    stringPtrIfNonEmpty(item.DepartmentClaimKey),
		HasClientSecret:       item.ClientSecret != "" || item.CredentialUnavailable,
		CredentialUnavailable: &item.CredentialUnavailable,
		Status:                openapi.SystemSsoIdentityProviderStatus(item.Status),
		RuntimeEnabled:        runtimeEnabled,
		RoleClaimKey:          roleClaimKey,
		DefaultRoleId:         int64PtrIfNonZero(item.DefaultRoleID),
		RoleMappings:          toOpenAPIIdentityProviderRoleMappings(item.RoleMappings),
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
			AllowedValues: append([]string{}, item.AllowedValues...),
		})
	}
	return out
}

func toOpenAPIIdentityProviderRoleMappings(items []identityprovider.RoleClaimMapping) []openapi.SystemSsoIdentityProviderRoleMapping {
	out := make([]openapi.SystemSsoIdentityProviderRoleMapping, 0, len(items))
	for _, item := range items {
		out = append(out, openapi.SystemSsoIdentityProviderRoleMapping{
			ClaimValue: item.ClaimValue,
			RoleId:     int64(item.RoleID),
		})
	}
	return out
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
