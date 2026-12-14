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
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	authuserrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/auth_user"
	loginlockoutrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/login_lockout"
	authserviceaccountrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/service_account"
	sessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/session"
	externalidentityrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/external_identity"
	identityproviderrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/identity_provider"
	rolerepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/role"
	userrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/user"
)

type Usecase struct {
	AuthUsers                 authuserrepo.Repository
	Users                     userrepo.Repository
	Roles                     rolerepo.Repository
	IdentityProviders         identityproviderrepo.Repository
	ExternalIdentities        externalidentityrepo.Repository
	SSOBootstrapConfig        *interfaces.SSOProviderConfig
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

	res, err := u.issueSession(ctx, rctx, authUser.UserID, authUser.RoleID, authUser.AuthGeneration, ipAddress, userAgent, now)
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
	if sess.SessionID == 0 || sess.UserID == 0 || !sess.IsActive || !sess.ExpiresAt.After(now) {
		return LoginResult{}, interfaces.ErrUnauthorized
	}
	if sess.ForcePasswordChange {
		u.recordAuthAudit(ctx, rctx, activitylogrepo.CreateInput{
			UserID: sess.UserID, Action: "auth.refresh.denied", ResourceType: "auth_session",
			ResourceID: sess.SessionID, SessionID: formatSessionID(sess.SessionID),
			DetailsJSON: marshalAuditDetails(map[string]any{"reason": "password_change_required"}),
			IPAddress:   rctx.IP, UserAgent: rctx.UserAgent,
		})
		return LoginResult{}, ErrPasswordChangeRequired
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

func (u Usecase) issueSession(ctx context.Context, rctx requestcontext.RequestContext, userID, roleID, authGeneration uint64, ipAddress, userAgent string, now time.Time) (LoginResult, error) {
	refreshTok, refreshHash, err := generateRefreshToken()
	if err != nil {
		return LoginResult{}, interfaces.ErrUnavailable
	}

	expiresAt := now.UTC().Add(u.RefreshTTL)
	sessionID, err := u.Sessions.CreateSession(ctx, rctx, userID, authGeneration, refreshHash, expiresAt, ipAddress, userAgent)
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
