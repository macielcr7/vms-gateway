package iam

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	externalidentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/external_identity"
	identityprovider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	externalidentityrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/external_identity"
	identityproviderrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/identity_provider"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

func (u Usecase) GetIdentityProviderByProviderKey(ctx context.Context, rctx requestcontext.RequestContext, providerKey string) (identityprovider.IdentityProvider, error) {
	if u.IdentityProviders == nil {
		return identityprovider.IdentityProvider{}, interfaces.ErrUnavailable
	}
	return u.IdentityProviders.GetIdentityProviderByProviderKey(ctx, rctx, strings.TrimSpace(providerKey))
}

func (u Usecase) ListIdentityProviders(ctx context.Context, rctx requestcontext.RequestContext) ([]identityprovider.IdentityProvider, error) {
	if u.IdentityProviders == nil {
		return nil, interfaces.ErrUnavailable
	}
	return u.IdentityProviders.ListIdentityProviders(ctx, rctx)
}

func (u Usecase) UpsertIdentityProvider(ctx context.Context, rctx requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (identityprovider.IdentityProvider, error) {
	if u.IdentityProviders == nil {
		return identityprovider.IdentityProvider{}, interfaces.ErrUnavailable
	}
	in.ProviderKey = strings.TrimSpace(in.ProviderKey)
	in.Name = strings.TrimSpace(in.Name)
	in.Type = strings.TrimSpace(in.Type)
	in.IssuerURL = strings.TrimSpace(in.IssuerURL)
	in.ClientID = strings.TrimSpace(in.ClientID)
	in.RedirectURL = strings.TrimSpace(in.RedirectURL)
	if err := validateSSOConfig(&in); err != nil {
		return identityprovider.IdentityProvider{}, err
	}
	in.AllowedEmailDomains = normalizeIdentityProviderDomains(in.AllowedEmailDomains)
	in.RequiredClaims = normalizeIdentityProviderRequiredClaims(in.RequiredClaims)
	if in.ProviderKey == "" || in.Name == "" {
		return identityprovider.IdentityProvider{}, interfaces.ErrInvalidArgument
	}
	if in.Status == iamstatus.EntityStatusUnspecified {
		in.Status = iamstatus.EntityStatusActive
	}
	if !in.ApplyAllowedEmailDomainPolicy {
		in.AllowedEmailDomains = nil
	}
	if !in.ApplyRequiredClaimsPolicy {
		in.RequiredClaims = nil
	}
	in.DepartmentClaimKey = strings.TrimSpace(in.DepartmentClaimKey)
	if !in.ApplyProfileSyncPolicy {
		in.SyncEmail = false
		in.SyncFullName = false
		in.SyncRole = true
		in.DepartmentClaimKey = ""
	}
	in.RoleClaimKey = strings.TrimSpace(in.RoleClaimKey)
	in.RoleMappings = normalizeIdentityProviderRoleMappings(in.RoleMappings)
	if in.ClientSecret != nil {
		value := strings.TrimSpace(*in.ClientSecret)
		in.ClientSecret = &value
	}
	if in.ApplyRoleMappingConfig {
		if len(in.RoleMappings) > 0 && in.RoleClaimKey == "" {
			return identityprovider.IdentityProvider{}, interfaces.ErrInvalidArgument
		}
		if in.RoleClaimKey != "" && len(in.RoleMappings) == 0 && in.DefaultRoleID == 0 {
			return identityprovider.IdentityProvider{}, interfaces.ErrInvalidArgument
		}
		if err := u.ValidateIdentityProviderRoleConfig(ctx, rctx, in.DefaultRoleID, in.RoleMappings); err != nil {
			return identityprovider.IdentityProvider{}, err
		}
	}
	action := "iam.identity_provider.created"
	existing, err := u.IdentityProviders.GetIdentityProviderByProviderKey(ctx, rctx, in.ProviderKey)
	switch {
	case err == nil && (in.CreateOnly || existing.MetadataOnly):
		return identityprovider.IdentityProvider{}, interfaces.ErrConflict
	case err == nil:
		action = "iam.identity_provider.updated"
		if in.ClientSecret == nil && existing.ClientSecret == "" && in.Status == iamstatus.EntityStatusActive {
			return identityprovider.IdentityProvider{}, interfaces.ErrInvalidArgument
		}
	case errors.Is(err, interfaces.ErrNotFound):
		if in.UpdateOnly {
			return identityprovider.IdentityProvider{}, interfaces.ErrNotFound
		}
	default:
		return identityprovider.IdentityProvider{}, err
	}
	item, err := u.IdentityProviders.UpsertIdentityProvider(ctx, rctx, in)
	if err != nil {
		return identityprovider.IdentityProvider{}, err
	}
	u.recordIAMAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       rctx.UserID,
		Action:       action,
		ResourceType: "identity_provider",
		ResourceID:   item.ID,
		DetailsJSON: mustMarshalAuditDetails(map[string]any{
			"identity_provider_id":  item.ID,
			"provider_key":          item.ProviderKey,
			"name":                  item.Name,
			"status":                item.Status,
			"allow_email_linking":   item.AllowEmailLinking,
			"allowed_email_domains": item.AllowedEmailDomains,
		}),
		IPAddress: rctx.IP,
		UserAgent: rctx.UserAgent,
	})
	return item, nil
}

func (u Usecase) ListExternalIdentities(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, filter externalidentityrepo.ListFilter) ([]externalidentity.ExternalIdentity, pagination.Meta, error) {
	if u.ExternalIdentities == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	filter.Query = strings.TrimSpace(filter.Query)
	scope, err := u.loadDelegatedAdminScope(ctx, rctx)
	if err != nil {
		return nil, pagination.Meta{}, err
	}
	filter.DelegatedAssignableOnly = scope.restricted
	return u.ExternalIdentities.ListExternalIdentities(ctx, rctx, p, filter)
}

func (u Usecase) GetExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID uint64) (externalidentity.ExternalIdentity, error) {
	if u.ExternalIdentities == nil {
		return externalidentity.ExternalIdentity{}, interfaces.ErrUnavailable
	}
	if externalIdentityID == 0 {
		return externalidentity.ExternalIdentity{}, interfaces.ErrInvalidArgument
	}
	return u.ExternalIdentities.GetExternalIdentity(ctx, rctx, externalIdentityID)
}

func (u Usecase) DeleteExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID uint64) error {
	if u.ExternalIdentities == nil {
		return interfaces.ErrUnavailable
	}
	if externalIdentityID == 0 {
		return interfaces.ErrInvalidArgument
	}
	item, err := u.ExternalIdentities.GetExternalIdentity(ctx, rctx, externalIdentityID)
	if err != nil {
		return err
	}
	if _, err := u.ensureUserManageable(ctx, rctx, item.UserID); err != nil {
		return err
	}
	if err := u.ExternalIdentities.DeleteExternalIdentity(ctx, rctx, externalIdentityID, item.UserID); err != nil {
		return err
	}
	u.recordIAMAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       rctx.UserID,
		Action:       "iam.external_identity.deleted",
		ResourceType: "external_identity",
		ResourceID:   item.ID,
		DetailsJSON: mustMarshalAuditDetails(map[string]any{
			"external_identity_id": item.ID,
			"provider_key":         item.ProviderKey,
			"user_id":              item.UserID,
		}),
		IPAddress: rctx.IP,
		UserAgent: rctx.UserAgent,
	})
	return nil
}

func (u Usecase) RebindExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID, userID uint64) (externalidentity.ExternalIdentity, error) {
	current, err := u.EnsureExternalIdentityRebindAllowed(ctx, rctx, externalIdentityID, userID)
	if err != nil {
		return externalidentity.ExternalIdentity{}, err
	}

	existing, err := u.ExternalIdentities.GetExternalIdentityByProviderUser(ctx, rctx, current.IdentityProviderID, userID)
	if err == nil && existing.ID != current.ID {
		return externalidentity.ExternalIdentity{}, interfaces.ErrConflict
	}
	if err != nil && err != interfaces.ErrNotFound {
		return externalidentity.ExternalIdentity{}, err
	}

	item, err := u.ExternalIdentities.RebindExternalIdentity(ctx, rctx, externalIdentityID, userID, current.UserID)
	if err != nil {
		return externalidentity.ExternalIdentity{}, err
	}
	if current.UserID == userID {
		return item, nil
	}
	u.recordIAMAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       rctx.UserID,
		Action:       "iam.external_identity.rebound",
		ResourceType: "external_identity",
		ResourceID:   item.ID,
		DetailsJSON: mustMarshalAuditDetails(map[string]any{
			"external_identity_id": item.ID,
			"provider_key":         item.ProviderKey,
			"previous_user_id":     current.UserID,
			"user_id":              item.UserID,
		}),
		IPAddress: rctx.IP,
		UserAgent: rctx.UserAgent,
	})
	return item, nil
}

// EnsureExternalIdentityRebindAllowed checks current access to both sides of a binding.
func (u Usecase) EnsureExternalIdentityRebindAllowed(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID, userID uint64) (externalidentity.ExternalIdentity, error) {
	if u.ExternalIdentities == nil || u.Users == nil {
		return externalidentity.ExternalIdentity{}, interfaces.ErrUnavailable
	}
	if externalIdentityID == 0 || userID == 0 {
		return externalidentity.ExternalIdentity{}, interfaces.ErrInvalidArgument
	}
	current, err := u.ExternalIdentities.GetExternalIdentity(ctx, rctx, externalIdentityID)
	if err != nil {
		return externalidentity.ExternalIdentity{}, err
	}
	if _, err := u.ensureUserManageable(ctx, rctx, current.UserID); err != nil {
		return externalidentity.ExternalIdentity{}, err
	}
	targetUser, err := u.ensureUserManageable(ctx, rctx, userID)
	if err != nil {
		return externalidentity.ExternalIdentity{}, err
	}
	if targetUser.Status != iamstatus.EntityStatusActive {
		return externalidentity.ExternalIdentity{}, interfaces.ErrInvalidArgument
	}
	return current, nil
}

func (u Usecase) recordIAMAudit(ctx context.Context, rctx requestcontext.RequestContext, input activitylogrepo.CreateInput) {
	if u.ActivityLogs == nil {
		return
	}
	_, _ = u.ActivityLogs.Create(ctx, rctx, input)
}

// ValidateIdentityProviderRoleConfig checks every role in the provider's assignment policy.
func (u Usecase) ValidateIdentityProviderRoleConfig(ctx context.Context, rctx requestcontext.RequestContext, defaultRoleID uint64, mappings []identityprovider.RoleClaimMapping) error {
	if defaultRoleID > 0 {
		if err := u.EnsureRoleAssignable(ctx, rctx, defaultRoleID); err != nil {
			return err
		}
	}
	if len(mappings) == 0 {
		return nil
	}
	seen := make(map[string]uint64, len(mappings))
	for _, item := range mappings {
		if item.RoleID == 0 || strings.TrimSpace(item.ClaimValue) == "" {
			return interfaces.ErrInvalidArgument
		}
		key := strings.ToLower(strings.TrimSpace(item.ClaimValue))
		if existingRoleID, exists := seen[key]; exists && existingRoleID != item.RoleID {
			return interfaces.ErrInvalidArgument
		}
		seen[key] = item.RoleID
		if err := u.EnsureRoleAssignable(ctx, rctx, item.RoleID); err != nil {
			return err
		}
	}
	return nil
}

func normalizeIdentityProviderRoleMappings(items []identityprovider.RoleClaimMapping) []identityprovider.RoleClaimMapping {
	if len(items) == 0 {
		return nil
	}
	out := make([]identityprovider.RoleClaimMapping, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item.ClaimValue = strings.TrimSpace(item.ClaimValue)
		if item.ClaimValue == "" || item.RoleID == 0 {
			continue
		}
		key := strings.ToLower(item.ClaimValue) + "|" + strconv.FormatUint(item.RoleID, 10)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeIdentityProviderDomains(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item = strings.ToLower(strings.TrimSpace(item))
		item = strings.TrimPrefix(item, "@")
		if item == "" {
			continue
		}
		if _, exists := seen[item]; exists {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeIdentityProviderRequiredClaims(items []identityprovider.RequiredClaim) []identityprovider.RequiredClaim {
	if len(items) == 0 {
		return nil
	}
	out := make([]identityprovider.RequiredClaim, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item.ClaimKey = strings.TrimSpace(item.ClaimKey)
		item.AllowedValues = normalizeIdentityProviderRequiredClaimValues(item.AllowedValues)
		if item.ClaimKey == "" || len(item.AllowedValues) == 0 {
			continue
		}
		key := strings.ToLower(item.ClaimKey) + "|" + strings.ToLower(strings.Join(item.AllowedValues, "|"))
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeIdentityProviderRequiredClaimValues(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		key := strings.ToLower(item)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
