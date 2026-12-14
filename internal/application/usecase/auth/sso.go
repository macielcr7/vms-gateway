package auth

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/application/service/sso"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	iamidentityprovider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	iamuser "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	externalidentityrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/external_identity"
	identityproviderrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/identity_provider"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

// LoginWithSSO starts a local session for an identity verified by the provider adapter.
func (u Usecase) LoginWithSSO(ctx context.Context, rctx requestcontext.RequestContext, provider interfaces.SSOProviderDescriptor, identity interfaces.SSOIdentity, ipAddress, userAgent string, now time.Time) (LoginResult, error) {
	if u.Users == nil || u.IdentityProviders == nil || u.ExternalIdentities == nil || u.Sessions == nil || u.TokenSigner == nil {
		return LoginResult{}, interfaces.ErrUnavailable
	}

	provider.ID = strings.TrimSpace(provider.ID)
	provider.IssuerURL = strings.TrimSpace(provider.IssuerURL)
	identity.Email = strings.TrimSpace(identity.Email)
	identity.FullName = strings.TrimSpace(identity.FullName)

	if provider.ID == "" || provider.IssuerURL == "" || identity.Subject == "" || !strings.EqualFold(identity.ProviderID, provider.ID) {
		return LoginResult{}, interfaces.ErrInvalidArgument
	}

	deny := func(reason string) (LoginResult, error) {
		u.recordSSODenial(ctx, rctx, provider.ID, reason, ipAddress, userAgent)
		return LoginResult{}, interfaces.ErrUnauthorized
	}

	stored, err := u.IdentityProviders.UpsertIdentityProvider(ctx, rctx, identityproviderrepo.UpsertInput{
		ProviderKey:       provider.ID,
		Name:              defaultString(provider.Name, provider.ID),
		Type:              defaultString(provider.Type, "oidc"),
		IssuerURL:         provider.IssuerURL,
		AllowEmailLinking: true,
		Status:            iamstatus.EntityStatusActive,
	})
	if errors.Is(err, interfaces.ErrUnauthorized) || errors.Is(err, interfaces.ErrForbidden) || errors.Is(err, interfaces.ErrConflict) {
		return deny("provider_changed")
	}
	if err != nil {
		return LoginResult{}, err
	}
	identityProvider, fromBootstrap := sso.EffectiveProvider(stored, u.SSOBootstrapConfig)
	if identityProvider.ID == 0 || identityProvider.Status != iamstatus.EntityStatusActive ||
		identityProvider.Type != "oidc" || identityProvider.IssuerURL != provider.IssuerURL ||
		(identityProvider.MetadataOnly && !fromBootstrap) {
		return deny("provider_changed")
	}
	if !isSSOEmailAllowed(identityProvider, identity.Email) {
		return deny("email_domain_not_allowed")
	}
	if !isSSOClaimsAllowed(identityProvider, identity.Claims) {
		return deny("required_claims_not_satisfied")
	}

	user, bindingID, err := u.resolveSSOUser(ctx, rctx, identityProvider, identity)
	if errors.Is(err, interfaces.ErrUnauthorized) || errors.Is(err, interfaces.ErrForbidden) {
		return deny("identity_not_admitted")
	}
	if err != nil {
		return LoginResult{}, err
	}

	roleID := user.RoleID
	if identityProvider.SyncRole {
		mappedRoleID, enforced, err := resolveSSORole(identityProvider, identity.Claims)
		if err != nil {
			return deny("role_mapping_not_satisfied")
		}
		if enforced {
			roleID = mappedRoleID
		}
	}
	if roleID == syndicRoleID && user.CondominiumID == 0 {
		return deny("missing_condominium_scope")
	}

	if _, err := u.ExternalIdentities.UpsertExternalIdentity(ctx, rctx, externalidentityrepo.UpsertInput{
		ExpectedExternalIdentityID: bindingID,
		IdentityProviderID:         identityProvider.ID,
		UserID:                     user.ID,
		ExternalSubject:            identity.Subject,
		ExternalEmail:              identity.Email,
		ExternalName:               identity.FullName,
		LastLoginAt:                now.UTC(),
		ExpectedIssuer:             provider.IssuerURL,
	}); err != nil {
		if errors.Is(err, interfaces.ErrConflict) || errors.Is(err, interfaces.ErrNotFound) || errors.Is(err, interfaces.ErrUnauthorized) || errors.Is(err, interfaces.ErrForbidden) {
			return deny("binding_changed")
		}
		return LoginResult{}, err
	}

	patch, profileFieldsSynced := ssoProfilePatch(user, identityProvider, identity)
	roleSynced := roleID != user.RoleID
	if roleSynced {
		patch.RoleID = &roleID
	}
	if roleSynced || len(profileFieldsSynced) != 0 {
		updated, err := u.Users.UpdateUser(ctx, rctx, user.ID, patch)
		if err != nil {
			return LoginResult{}, err
		}
		if roleSynced && u.RBACCache != nil {
			u.RBACCache.InvalidateRoles(user.RoleID, roleID)
		}
		if updated.ID != 0 {
			user.AuthGeneration = updated.AuthGeneration
			if updated.RoleID != 0 {
				roleID = updated.RoleID
			}
		}
	}
	res, err := u.issueSession(ctx, rctx, user.ID, roleID, user.AuthGeneration, ipAddress, userAgent, now.UTC())
	if err != nil {
		return LoginResult{}, err
	}

	u.observeAuthEvent("sso", "success")
	u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       user.ID,
		Action:       "auth.sso.success",
		ResourceType: "auth_session",
		ResourceID:   res.SessionID,
		DetailsJSON: marshalAuditDetails(map[string]any{
			"provider_id":     provider.ID,
			"created_binding": bindingID == 0,
			"profile_synced":  len(profileFieldsSynced) > 0,
			"profile_fields":  profileFieldsSynced,
			"role_synced":     roleSynced,
			"role_id":         roleID,
		}),
		IPAddress: ipAddress,
		UserAgent: userAgent,
		SessionID: formatSessionID(res.SessionID),
	})

	return res, nil
}

// RecordSSOProviderDenial records a refusal from the IdP after the callback state has been validated.
func (u Usecase) RecordSSOProviderDenial(ctx context.Context, rctx requestcontext.RequestContext, providerID string) {
	u.recordSSODenial(ctx, rctx, providerID, "provider_access_denied", rctx.IP, rctx.UserAgent)
}

// RecordSSOIdentityVerificationFailure records a callback rejected while verifying the external identity.
func (u Usecase) RecordSSOIdentityVerificationFailure(ctx context.Context, rctx requestcontext.RequestContext, providerID string) {
	u.recordSSODenial(ctx, rctx, providerID, "identity_verification_failed", rctx.IP, rctx.UserAgent)
}

func (u Usecase) recordSSODenial(ctx context.Context, rctx requestcontext.RequestContext, providerID, reason, ipAddress, userAgent string) {
	u.observeAuthEvent("sso", "denied")
	u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
		Action:       "auth.sso.denied",
		ResourceType: "auth",
		DetailsJSON: marshalAuditDetails(map[string]any{
			"provider_id": providerID,
			"reason":      reason,
		}),
		IPAddress: ipAddress,
		UserAgent: userAgent,
	})
}

func (u Usecase) resolveSSOUser(ctx context.Context, rctx requestcontext.RequestContext, provider iamidentityprovider.IdentityProvider, identity interfaces.SSOIdentity) (iamuser.User, uint64, error) {
	explicit, err := u.ExternalIdentities.GetExternalIdentityByProviderSubject(ctx, rctx, provider.ID, identity.Subject)
	if err == nil {
		if explicit.ID == 0 || explicit.ExternalSubject != identity.Subject {
			return iamuser.User{}, 0, interfaces.ErrUnauthorized
		}
		found, err := u.Users.GetUser(ctx, rctx, explicit.UserID)
		if err != nil {
			return iamuser.User{}, 0, err
		}
		if found.Status != iamstatus.EntityStatusActive {
			return iamuser.User{}, 0, interfaces.ErrUnauthorized
		}
		return found, explicit.ID, nil
	}
	if !errors.Is(err, interfaces.ErrNotFound) {
		return iamuser.User{}, 0, err
	}

	if !provider.AllowEmailLinking || !identity.EmailVerified || len(provider.AllowedEmailDomains) == 0 {
		return iamuser.User{}, 0, interfaces.ErrUnauthorized
	}

	var match iamuser.User
	query := pagination.Pagination{Page: 1, PerPage: 50, Query: identity.Email}
	for {
		items, meta, err := u.Users.ListUsers(ctx, rctx, query, 0, iamstatus.EntityStatusActive, false)
		if err != nil {
			return iamuser.User{}, 0, err
		}
		for _, item := range items {
			if item.Status != iamstatus.EntityStatusActive || !strings.EqualFold(strings.TrimSpace(item.Email), identity.Email) {
				continue
			}
			if match.ID != 0 {
				return iamuser.User{}, 0, interfaces.ErrUnauthorized
			}
			match = item
		}
		if len(items) == 0 || uint64(query.Page)*uint64(query.PerPage) >= meta.Total {
			break
		}
		query.Page++
	}
	if match.ID == 0 {
		return iamuser.User{}, 0, interfaces.ErrUnauthorized
	}

	existing, err := u.ExternalIdentities.GetExternalIdentityByProviderUser(ctx, rctx, provider.ID, match.ID)
	if err == nil {
		if existing.ID == 0 || existing.ExternalSubject != identity.Subject {
			return iamuser.User{}, 0, interfaces.ErrUnauthorized
		}
		return match, existing.ID, nil
	}
	if !errors.Is(err, interfaces.ErrNotFound) {
		return iamuser.User{}, 0, err
	}
	return match, 0, nil
}

func isSSOEmailAllowed(provider iamidentityprovider.IdentityProvider, email string) bool {
	if len(provider.AllowedEmailDomains) == 0 {
		return true
	}
	domain := emailDomain(email)
	if domain == "" {
		return false
	}
	for _, allowed := range provider.AllowedEmailDomains {
		if strings.EqualFold(strings.TrimSpace(allowed), domain) {
			return true
		}
	}
	return false
}

func isSSOClaimsAllowed(provider iamidentityprovider.IdentityProvider, claims map[string][]string) bool {
	if len(provider.RequiredClaims) == 0 {
		return true
	}
	for _, requirement := range provider.RequiredClaims {
		claimValues := claimValuesForKey(claims, requirement.ClaimKey)
		if len(claimValues) == 0 {
			return false
		}
		if !hasRequiredClaimValue(claimValues, requirement.AllowedValues) {
			return false
		}
	}
	return true
}

func hasRequiredClaimValue(actualValues, allowedValues []string) bool {
	if len(actualValues) == 0 || len(allowedValues) == 0 {
		return false
	}
	for _, actualValue := range actualValues {
		for _, allowedValue := range allowedValues {
			if strings.EqualFold(strings.TrimSpace(actualValue), strings.TrimSpace(allowedValue)) {
				return true
			}
		}
	}
	return false
}

func emailDomain(email string) string {
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return ""
	}
	at := strings.LastIndex(email, "@")
	return email[at+1:]
}

func ssoProfilePatch(current iamuser.User, provider iamidentityprovider.IdentityProvider, identity interfaces.SSOIdentity) (iamuser.UserPatch, []string) {
	patch := iamuser.UserPatch{}
	var fields []string

	if provider.SyncEmail && identity.EmailVerified && emailDomain(identity.Email) != "" && !strings.EqualFold(strings.TrimSpace(current.Email), identity.Email) {
		patch.Email = &identity.Email
		fields = append(fields, "email")
	}
	if provider.SyncFullName && identity.FullName != "" && strings.TrimSpace(current.FullName) != identity.FullName {
		patch.FullName = &identity.FullName
		fields = append(fields, "full_name")
	}
	if department, ok := firstClaimValue(identity.Claims, provider.DepartmentClaimKey); ok && strings.TrimSpace(current.Department) != department {
		patch.Department = &department
		fields = append(fields, "department")
	}

	return patch, fields
}

func resolveSSORole(provider iamidentityprovider.IdentityProvider, claims map[string][]string) (uint64, bool, error) {
	if strings.TrimSpace(provider.RoleClaimKey) == "" && provider.DefaultRoleID == 0 && len(provider.RoleMappings) == 0 {
		return 0, false, nil
	}

	if provider.RoleClaimKey != "" && len(provider.RoleMappings) > 0 {
		for _, claimValue := range claimValuesForKey(claims, provider.RoleClaimKey) {
			for _, mapping := range provider.RoleMappings {
				if strings.EqualFold(strings.TrimSpace(mapping.ClaimValue), strings.TrimSpace(claimValue)) {
					return mapping.RoleID, true, nil
				}
			}
		}
	}

	if provider.DefaultRoleID > 0 {
		return provider.DefaultRoleID, true, nil
	}

	return 0, true, interfaces.ErrUnauthorized
}

func claimValuesForKey(claims map[string][]string, key string) []string {
	key = strings.TrimSpace(key)
	if key == "" || len(claims) == 0 {
		return nil
	}
	for claimKey, values := range claims {
		if strings.EqualFold(strings.TrimSpace(claimKey), key) {
			return values
		}
	}
	return nil
}

func firstClaimValue(claims map[string][]string, key string) (string, bool) {
	for _, value := range claimValuesForKey(claims, key) {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		return value, true
	}
	return "", false
}

func defaultString(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value != "" {
		return value
	}
	return strings.TrimSpace(fallback)
}
