package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	iamexternalidentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/external_identity"
	iamidentityprovider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	iamuser "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	authuserrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/auth_user"
	loginlockoutrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/login_lockout"
	authserviceaccountrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/service_account"
	sessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/session"
	externalidentityrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/external_identity"
	identityproviderrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/identity_provider"
	rolerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/role"
	userrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/user"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type Usecase struct {
	AuthUsers                 authuserrepo.Repository
	Users                     userrepo.Repository
	Roles                     rolerepo.Repository
	IdentityProviders         identityproviderrepo.Repository
	ExternalIdentities        externalidentityrepo.Repository
	LoginLockouts             loginlockoutrepo.Repository
	ServiceAccounts           authserviceaccountrepo.Repository
	Sessions                  sessionrepo.RefreshRepository
	ActivityLogs              activitylogrepo.Repository
	TokenSigner               interfaces.AccessTokenSigner
	Observer                  interfaces.AuthObserver
	RBACCache                 interfaces.RBACInvalidator
	AccessTTL                 time.Duration
	RefreshTTL                time.Duration
	LoginLockoutEnabled       bool
	LoginLockoutThreshold     uint32
	LoginLockoutWindowSeconds uint32
	LoginLockoutBaseSeconds   uint32
	LoginLockoutMaxSeconds    uint32
}

type LoginResult struct {
	AccessToken  string
	RefreshToken string
	TokenType    string
	ExpiresInSec int
	UserID       uint64
	SessionID    uint64
}

const syndicRoleID uint64 = 4

func (u Usecase) Login(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, password, ipAddress, userAgent string, now time.Time) (LoginResult, error) {
	if u.AuthUsers == nil || u.Sessions == nil || u.TokenSigner == nil {
		return LoginResult{}, interfaces.ErrUnavailable
	}
	if u.LoginLockoutEnabled && u.LoginLockouts == nil {
		return LoginResult{}, interfaces.ErrUnavailable
	}
	usernameOrEmail = strings.TrimSpace(usernameOrEmail)
	if usernameOrEmail == "" || password == "" {
		return LoginResult{}, interfaces.ErrInvalidArgument
	}
	now = now.UTC()

	if u.LoginLockoutEnabled {
		state, err := u.LoginLockouts.GetState(ctx, rctx, usernameOrEmail, ipAddress, now)
		if err != nil {
			u.observeAuthEvent("login", "lockout_unavailable")
			return LoginResult{}, interfaces.ErrUnavailable
		}
		if state.Active {
			u.observeAuthEvent("login", "locked")
			u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
				Action:       "auth.login.locked",
				ResourceType: "auth",
				DetailsJSON: marshalAuditDetails(map[string]any{
					"username_or_email":   strings.TrimSpace(usernameOrEmail),
					"retry_after_seconds": int64(state.RetryAfter / time.Second),
				}),
				IPAddress: ipAddress,
				UserAgent: userAgent,
			})
			return LoginResult{}, NewLoginLockedError(state.RetryAfter)
		}
	}

	authUser, err := u.AuthUsers.AuthenticateUser(ctx, rctx, usernameOrEmail, password)
	if err != nil {
		if u.LoginLockoutEnabled && errors.Is(err, interfaces.ErrUnauthorized) {
			state, triggered, lockErr := u.LoginLockouts.RegisterFailure(ctx, rctx, usernameOrEmail, ipAddress, now, loginlockoutrepo.Policy{
				Threshold:          u.LoginLockoutThreshold,
				WindowSeconds:      u.LoginLockoutWindowSeconds,
				BaseLockoutSeconds: u.LoginLockoutBaseSeconds,
				MaxLockoutSeconds:  u.LoginLockoutMaxSeconds,
			})
			if lockErr != nil {
				u.observeAuthEvent("login", "lockout_unavailable")
				return LoginResult{}, interfaces.ErrUnavailable
			}
			if triggered || state.Active {
				u.observeAuthEvent("login", "lockout_triggered")
				u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
					Action:       "auth.login.lockout_triggered",
					ResourceType: "auth",
					DetailsJSON: marshalAuditDetails(map[string]any{
						"username_or_email":   strings.TrimSpace(usernameOrEmail),
						"retry_after_seconds": int64(state.RetryAfter / time.Second),
					}),
					IPAddress: ipAddress,
					UserAgent: userAgent,
				})
				return LoginResult{}, NewLoginLockedError(state.RetryAfter)
			}
		}
		if errors.Is(err, interfaces.ErrUnauthorized) {
			u.observeAuthEvent("login", "denied")
			u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
				Action:       "auth.login.denied",
				ResourceType: "auth",
				DetailsJSON: marshalAuditDetails(map[string]any{
					"username_or_email": strings.TrimSpace(usernameOrEmail),
				}),
				IPAddress: ipAddress,
				UserAgent: userAgent,
			})
		}
		return LoginResult{}, err
	}
	if authUser.RoleID == syndicRoleID && authUser.CondominiumID == 0 {
		u.observeAuthEvent("login", "denied")
		u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
			Action:       "auth.login.denied",
			ResourceType: "auth",
			DetailsJSON: marshalAuditDetails(map[string]any{
				"username_or_email": strings.TrimSpace(usernameOrEmail),
				"reason":            "missing_condominium_scope",
			}),
			IPAddress: ipAddress,
			UserAgent: userAgent,
		})
		return LoginResult{}, interfaces.ErrUnauthorized
	}

	if u.LoginLockoutEnabled {
		if err := u.LoginLockouts.ClearState(ctx, rctx, usernameOrEmail, ipAddress); err != nil {
			u.observeAuthEvent("login", "lockout_unavailable")
			return LoginResult{}, interfaces.ErrUnavailable
		}
	}

	res, err := u.issueSession(ctx, rctx, authUser.UserID, authUser.RoleID, ipAddress, userAgent, now)
	if err != nil {
		return LoginResult{}, err
	}

	u.observeAuthEvent("login", "success")
	u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       authUser.UserID,
		Action:       "auth.login.success",
		ResourceType: "auth_session",
		ResourceID:   res.SessionID,
		DetailsJSON: marshalAuditDetails(map[string]any{
			"username_or_email": strings.TrimSpace(usernameOrEmail),
		}),
		IPAddress: ipAddress,
		UserAgent: userAgent,
		SessionID: formatSessionID(res.SessionID),
	})

	return res, nil
}

func (u Usecase) LoginWithSSO(ctx context.Context, rctx requestcontext.RequestContext, provider interfaces.SSOProviderDescriptor, identity interfaces.SSOIdentity, ipAddress, userAgent string, now time.Time) (LoginResult, error) {
	if u.Users == nil || u.IdentityProviders == nil || u.ExternalIdentities == nil || u.Sessions == nil || u.TokenSigner == nil {
		return LoginResult{}, interfaces.ErrUnavailable
	}

	provider.ID = strings.TrimSpace(provider.ID)
	provider.Name = strings.TrimSpace(provider.Name)
	provider.Type = strings.TrimSpace(provider.Type)
	provider.IssuerURL = strings.TrimSpace(provider.IssuerURL)
	identity.Email = strings.TrimSpace(identity.Email)
	identity.Subject = strings.TrimSpace(identity.Subject)
	identity.FullName = strings.TrimSpace(identity.FullName)

	if provider.ID == "" || identity.Email == "" || identity.Subject == "" {
		return LoginResult{}, interfaces.ErrInvalidArgument
	}

	identityProvider, err := u.IdentityProviders.UpsertIdentityProvider(ctx, rctx, identityproviderrepo.UpsertInput{
		ProviderKey:                   provider.ID,
		Name:                          defaultString(provider.Name, provider.ID),
		Type:                          defaultString(provider.Type, "oidc"),
		IssuerURL:                     provider.IssuerURL,
		AllowEmailLinking:             true,
		ApplyAllowedEmailDomainPolicy: false,
		ApplyEmailLinkingPolicy:       false,
		ApplyRequiredClaimsPolicy:     false,
		ApplyProfileSyncPolicy:        false,
		Status:                        iamstatus.EntityStatusActive,
		ApplyRoleMappingConfig:        false,
	})
	if err != nil {
		return LoginResult{}, err
	}
	if !isSSOEmailAllowed(identityProvider, identity.Email) {
		u.observeAuthEvent("sso", "denied")
		u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
			Action:       "auth.sso.denied",
			ResourceType: "auth",
			DetailsJSON: marshalAuditDetails(map[string]any{
				"provider_id":           provider.ID,
				"email":                 identity.Email,
				"subject":               identity.Subject,
				"allow_email_linking":   identityProvider.AllowEmailLinking,
				"allowed_email_domains": identityProvider.AllowedEmailDomains,
				"reason":                "email_domain_not_allowed",
			}),
			IPAddress: ipAddress,
			UserAgent: userAgent,
		})
		return LoginResult{}, interfaces.ErrUnauthorized
	}
	if !isSSOClaimsAllowed(identityProvider, identity.Claims) {
		u.observeAuthEvent("sso", "denied")
		u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
			Action:       "auth.sso.denied",
			ResourceType: "auth",
			DetailsJSON: marshalAuditDetails(map[string]any{
				"provider_id":     provider.ID,
				"email":           identity.Email,
				"subject":         identity.Subject,
				"required_claims": identityProvider.RequiredClaims,
				"claims":          identity.Claims,
				"reason":          "required_claims_not_satisfied",
			}),
			IPAddress: ipAddress,
			UserAgent: userAgent,
		})
		return LoginResult{}, interfaces.ErrUnauthorized
	}

	userID, roleID, createdBinding, err := u.resolveSSOUser(ctx, rctx, identityProvider, identity)
	if err != nil {
		if errors.Is(err, interfaces.ErrUnauthorized) || errors.Is(err, interfaces.ErrForbidden) {
			u.observeAuthEvent("sso", "denied")
			u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
				Action:       "auth.sso.denied",
				ResourceType: "auth",
				DetailsJSON: marshalAuditDetails(map[string]any{
					"provider_id":           provider.ID,
					"email":                 identity.Email,
					"subject":               identity.Subject,
					"allow_email_linking":   identityProvider.AllowEmailLinking,
					"allowed_email_domains": identityProvider.AllowedEmailDomains,
				}),
				IPAddress: ipAddress,
				UserAgent: userAgent,
			})
		}
		return LoginResult{}, err
	}
	profileFieldsSynced, err := u.syncSSOProfile(ctx, rctx, userID, identityProvider, identity)
	if err != nil {
		return LoginResult{}, err
	}
	roleID, roleSynced, err := u.syncSSORole(ctx, rctx, userID, roleID, identityProvider, identity)
	if err != nil {
		if errors.Is(err, interfaces.ErrUnauthorized) || errors.Is(err, interfaces.ErrForbidden) {
			u.observeAuthEvent("sso", "denied")
		}
		return LoginResult{}, err
	}

	if _, err := u.ExternalIdentities.UpsertExternalIdentity(ctx, rctx, externalidentityrepo.UpsertInput{
		IdentityProviderID: identityProvider.ID,
		UserID:             userID,
		ExternalSubject:    identity.Subject,
		ExternalEmail:      identity.Email,
		ExternalName:       identity.FullName,
		LastLoginAt:        now.UTC(),
	}); err != nil {
		return LoginResult{}, err
	}

	res, err := u.issueSession(ctx, rctx, userID, roleID, ipAddress, userAgent, now.UTC())
	if err != nil {
		return LoginResult{}, err
	}

	u.observeAuthEvent("sso", "success")
	u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       userID,
		Action:       "auth.sso.success",
		ResourceType: "auth_session",
		ResourceID:   res.SessionID,
		DetailsJSON: marshalAuditDetails(map[string]any{
			"provider_id":     provider.ID,
			"email":           identity.Email,
			"subject":         identity.Subject,
			"created_binding": createdBinding,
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

func (u Usecase) resolveSSOUser(ctx context.Context, rctx requestcontext.RequestContext, identityProvider iamidentityprovider.IdentityProvider, identity interfaces.SSOIdentity) (uint64, uint64, bool, error) {
	if explicit, err := u.ExternalIdentities.GetExternalIdentityByProviderSubject(ctx, rctx, identityProvider.ID, identity.Subject); err == nil {
		found, err := u.Users.GetUser(ctx, rctx, explicit.UserID)
		if err != nil {
			return 0, 0, false, err
		}
		if found.Status != iamstatus.EntityStatusActive {
			return 0, 0, false, interfaces.ErrUnauthorized
		}
		return found.ID, found.RoleID, false, nil
	} else if !errors.Is(err, interfaces.ErrNotFound) {
		return 0, 0, false, err
	}

	if !identityProvider.AllowEmailLinking {
		return 0, 0, false, interfaces.ErrUnauthorized
	}

	items, _, err := u.Users.ListUsers(ctx, rctx, pagination.Pagination{
		Page:    1,
		PerPage: 50,
		Query:   identity.Email,
	}, 0, iamstatus.EntityStatusActive, false)
	if err != nil {
		return 0, 0, false, err
	}

	matches := make([]struct {
		UserID uint64
		RoleID uint64
	}, 0, 1)
	for _, item := range items {
		if !strings.EqualFold(strings.TrimSpace(item.Email), identity.Email) {
			continue
		}
		matches = append(matches, struct {
			UserID uint64
			RoleID uint64
		}{UserID: item.ID, RoleID: item.RoleID})
	}

	if len(matches) != 1 {
		return 0, 0, false, interfaces.ErrUnauthorized
	}

	if existing, err := u.ExternalIdentities.GetExternalIdentityByProviderUser(ctx, rctx, identityProvider.ID, matches[0].UserID); err == nil {
		if !sameSSOSubject(existing, identity.Subject) {
			return 0, 0, false, interfaces.ErrUnauthorized
		}
	} else if !errors.Is(err, interfaces.ErrNotFound) {
		return 0, 0, false, err
	}

	return matches[0].UserID, matches[0].RoleID, true, nil
}

func sameSSOSubject(existing iamexternalidentity.ExternalIdentity, subject string) bool {
	return strings.EqualFold(strings.TrimSpace(existing.ExternalSubject), strings.TrimSpace(subject))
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
	email = strings.TrimSpace(strings.ToLower(email))
	at := strings.LastIndex(email, "@")
	if at <= 0 || at >= len(email)-1 {
		return ""
	}
	return email[at+1:]
}

func (u Usecase) syncSSOProfile(ctx context.Context, rctx requestcontext.RequestContext, userID uint64, provider iamidentityprovider.IdentityProvider, identity interfaces.SSOIdentity) ([]string, error) {
	if !provider.SyncEmail && !provider.SyncFullName && strings.TrimSpace(provider.DepartmentClaimKey) == "" {
		return nil, nil
	}

	current, err := u.Users.GetUser(ctx, rctx, userID)
	if err != nil {
		return nil, err
	}

	patch := iamuser.UserPatch{}
	fields := make([]string, 0, 3)

	if provider.SyncEmail {
		email := strings.TrimSpace(identity.Email)
		if email != "" && !strings.EqualFold(strings.TrimSpace(current.Email), email) {
			patch.Email = &email
			fields = append(fields, "email")
		}
	}

	if provider.SyncFullName {
		fullName := strings.TrimSpace(identity.FullName)
		if fullName != "" && strings.TrimSpace(current.FullName) != fullName {
			patch.FullName = &fullName
			fields = append(fields, "full_name")
		}
	}

	if department, ok := firstClaimValue(identity.Claims, provider.DepartmentClaimKey); ok && strings.TrimSpace(current.Department) != department {
		patch.Department = &department
		fields = append(fields, "department")
	}

	if len(fields) == 0 {
		return nil, nil
	}

	if _, err := u.Users.UpdateUser(ctx, rctx, userID, patch); err != nil {
		return nil, err
	}

	return fields, nil
}

func (u Usecase) syncSSORole(ctx context.Context, rctx requestcontext.RequestContext, userID, currentRoleID uint64, provider iamidentityprovider.IdentityProvider, identity interfaces.SSOIdentity) (uint64, bool, error) {
	if !provider.SyncRole {
		return currentRoleID, false, nil
	}
	resolvedRoleID, enforced, err := resolveSSORole(provider, identity.Claims)
	if err != nil {
		return 0, false, err
	}
	if !enforced || resolvedRoleID == 0 || resolvedRoleID == currentRoleID {
		return currentRoleID, false, nil
	}

	updated, err := u.Users.UpdateUser(ctx, rctx, userID, iamuser.UserPatch{RoleID: &resolvedRoleID})
	if err != nil {
		return 0, false, err
	}
	if u.RBACCache != nil {
		u.RBACCache.InvalidateRoles(currentRoleID, resolvedRoleID)
	}
	if updated.RoleID != 0 {
		return updated.RoleID, true, nil
	}
	return resolvedRoleID, true, nil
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

func (u Usecase) Refresh(ctx context.Context, rctx requestcontext.RequestContext, refreshToken string, now time.Time) (LoginResult, error) {
	if u.Sessions == nil || u.TokenSigner == nil {
		return LoginResult{}, interfaces.ErrUnavailable
	}
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return LoginResult{}, interfaces.ErrInvalidArgument
	}

	hash := sha256Hex(refreshToken)
	sess, err := u.Sessions.GetSessionByRefreshTokenHash(ctx, rctx, hash)
	if err != nil {
		if errors.Is(err, interfaces.ErrUnauthorized) || errors.Is(err, interfaces.ErrNotFound) {
			u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
				Action:       "auth.refresh.denied",
				ResourceType: "auth",
				IPAddress:    rctx.IP,
				UserAgent:    rctx.UserAgent,
			})
			return LoginResult{}, interfaces.ErrUnauthorized
		}
		return LoginResult{}, err
	}
	if sess.RoleID == syndicRoleID && sess.CondominiumID == 0 {
		u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
			Action:       "auth.refresh.denied",
			ResourceType: "auth",
			DetailsJSON: marshalAuditDetails(map[string]any{
				"reason": "missing_condominium_scope",
			}),
			IPAddress: rctx.IP,
			UserAgent: rctx.UserAgent,
		})
		return LoginResult{}, interfaces.ErrUnauthorized
	}

	accessTok, _, err := u.TokenSigner.SignAccessToken(sess.SessionID, sess.UserID, sess.RoleID, u.AccessTTL, now.UTC())
	if err != nil {
		return LoginResult{}, interfaces.ErrUnavailable
	}

	newRefreshTok, newHash, err := generateRefreshToken()
	if err != nil {
		return LoginResult{}, interfaces.ErrUnavailable
	}
	expiresAt := now.UTC().Add(u.RefreshTTL)

	updated, err := u.Sessions.RotateSessionRefreshTokenIfCurrent(ctx, rctx, sess.SessionID, hash, newHash, expiresAt)
	if err != nil {
		return LoginResult{}, err
	}
	if !updated {
		return LoginResult{}, ErrRefreshNotCurrent
	}

	u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       sess.UserID,
		Action:       "auth.refresh.success",
		ResourceType: "auth_session",
		ResourceID:   sess.SessionID,
		IPAddress:    rctx.IP,
		UserAgent:    rctx.UserAgent,
		SessionID:    formatSessionID(sess.SessionID),
	})

	return LoginResult{
		AccessToken:  accessTok,
		RefreshToken: newRefreshTok,
		TokenType:    "Bearer",
		ExpiresInSec: int(u.AccessTTL.Seconds()),
		UserID:       sess.UserID,
		SessionID:    sess.SessionID,
	}, nil
}

func (u Usecase) issueSession(ctx context.Context, rctx requestcontext.RequestContext, userID, roleID uint64, ipAddress, userAgent string, now time.Time) (LoginResult, error) {
	refreshTok, refreshHash, err := generateRefreshToken()
	if err != nil {
		return LoginResult{}, interfaces.ErrUnavailable
	}

	expiresAt := now.UTC().Add(u.RefreshTTL)
	sessionID, err := u.Sessions.CreateSession(ctx, rctx, userID, refreshHash, expiresAt, ipAddress, userAgent)
	if err != nil {
		return LoginResult{}, err
	}

	accessTok, _, err := u.TokenSigner.SignAccessToken(sessionID, userID, roleID, u.AccessTTL, now.UTC())
	if err != nil {
		if _, logoutErr := u.Sessions.LogoutSession(ctx, rctx, sessionID); logoutErr != nil {
			u.observeAuthEvent("login", "session_cleanup_failed")
		}
		return LoginResult{}, interfaces.ErrUnavailable
	}

	return LoginResult{
		AccessToken:  accessTok,
		RefreshToken: refreshTok,
		TokenType:    "Bearer",
		ExpiresInSec: int(u.AccessTTL.Seconds()),
		UserID:       userID,
		SessionID:    sessionID,
	}, nil
}

// LogoutByRefreshToken revokes the session authenticated by the refresh token.
func (u Usecase) LogoutByRefreshToken(ctx context.Context, rctx requestcontext.RequestContext, refreshToken string, now time.Time) error {
	if u.Sessions == nil {
		return interfaces.ErrUnavailable
	}
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return interfaces.ErrUnauthorized
	}

	sess, err := u.Sessions.GetSessionByRefreshTokenHash(ctx, rctx, sha256Hex(refreshToken))
	if errors.Is(err, interfaces.ErrNotFound) || errors.Is(err, interfaces.ErrUnauthorized) {
		return interfaces.ErrUnauthorized
	}
	if err != nil {
		return err
	}
	if sess.SessionID == 0 || sess.UserID == 0 || !sess.IsActive || !sess.ExpiresAt.After(now) {
		return interfaces.ErrUnauthorized
	}

	rctx.UserID = sess.UserID
	rctx.RoleID = sess.RoleID
	rctx.CondominiumID = sess.CondominiumID
	return u.Logout(ctx, rctx, sess.UserID, sess.SessionID)
}

func (u Usecase) Logout(ctx context.Context, rctx requestcontext.RequestContext, userID, sessionID uint64) error {
	if u.Sessions == nil {
		return interfaces.ErrUnavailable
	}
	if userID == 0 {
		return interfaces.ErrUnauthorized
	}
	if sessionID != 0 {
		loggedOut, err := u.Sessions.LogoutSession(ctx, rctx, sessionID)
		if err == nil && loggedOut {
			u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
				UserID:       userID,
				Action:       "auth.logout.current_session",
				ResourceType: "auth_session",
				ResourceID:   sessionID,
				IPAddress:    rctx.IP,
				UserAgent:    rctx.UserAgent,
				SessionID:    formatSessionID(sessionID),
			})
		}
		return err
	}
	affected, err := u.Sessions.LogoutUserSessions(ctx, rctx, userID)
	if err == nil {
		u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
			UserID:       userID,
			Action:       "auth.logout.global_legacy",
			ResourceType: "user",
			ResourceID:   userID,
			DetailsJSON: marshalAuditDetails(map[string]any{
				"affected_sessions": affected,
			}),
			IPAddress: rctx.IP,
			UserAgent: rctx.UserAgent,
		})
	}
	return err
}

func (u Usecase) observeAuthEvent(event, result string) {
	if u.Observer == nil {
		return
	}
	u.Observer.ObserveAuthEvent(event, result)
}

func (u Usecase) recordAuthAudit(ctx context.Context, rctx requestcontext.RequestContext, input activitylogrepo.CreateInput) {
	if u.ActivityLogs == nil {
		return
	}
	_, _ = u.ActivityLogs.Create(ctx, rctx, input)
}

func marshalAuditDetails(details map[string]any) string {
	if len(details) == 0 {
		return ""
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return ""
	}
	return string(raw)
}

func formatSessionID(sessionID uint64) string {
	if sessionID == 0 {
		return ""
	}
	return strconv.FormatUint(sessionID, 10)
}

func generateRefreshToken() (token string, hash string, err error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", "", err
	}
	token = hex.EncodeToString(b[:])
	hash = sha256Hex(token)
	return token, hash, nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

var errUnreachable = errors.New("unreachable")
