package auth

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	authuser "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/auth_user"
	iamexternalidentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/external_identity"
	iamidentityprovider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	loginlockoutentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/login_lockout"
	roleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	iamuser "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	loginlockoutrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/login_lockout"
	externalidentityrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/external_identity"
	identityproviderrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/identity_provider"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type fakeAuthUsersRepo struct {
	authenticateFn func(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, password string) (authuser.AuthUser, error)
}

func (f fakeAuthUsersRepo) AuthenticateUser(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, password string) (authuser.AuthUser, error) {
	if f.authenticateFn != nil {
		return f.authenticateFn(ctx, rctx, usernameOrEmail, password)
	}
	return authuser.AuthUser{UserID: 1, RoleID: 2}, nil
}

type fakeSessionsRepo struct{}

func (fakeSessionsRepo) CreateSession(ctx context.Context, rctx requestcontext.RequestContext, userID, authGeneration uint64, refreshTokenHash string, expiresAt time.Time, ipAddress, userAgent string) (uint64, error) {
	return 10, nil
}
func (fakeSessionsRepo) GetSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (session.Session, error) {
	return session.Session{SessionID: sessionID, UserID: 1, RoleID: 2, IsActive: true, ExpiresAt: time.Now().Add(time.Hour)}, nil
}
func (fakeSessionsRepo) GetSessionByRefreshTokenHash(ctx context.Context, rctx requestcontext.RequestContext, refreshTokenHash string) (session.Session, error) {
	return session.Session{SessionID: 10, UserID: 1, RoleID: 2, IsActive: true, ExpiresAt: time.Now().Add(time.Hour)}, nil
}
func (fakeSessionsRepo) RotateSessionRefreshTokenIfCurrent(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64, expectedHash, refreshTokenHash string, expiresAt time.Time) (bool, error) {
	return true, nil
}
func (fakeSessionsRepo) LogoutSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (bool, error) {
	return true, nil
}
func (fakeSessionsRepo) LogoutUserSessions(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (uint64, error) {
	return 1, nil
}

type trackingSessionsRepo struct {
	logoutSessionID uint64
	logoutUserID    uint64
}

func (r *trackingSessionsRepo) CreateSession(ctx context.Context, rctx requestcontext.RequestContext, userID, authGeneration uint64, refreshTokenHash string, expiresAt time.Time, ipAddress, userAgent string) (uint64, error) {
	return 10, nil
}
func (r *trackingSessionsRepo) GetSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (session.Session, error) {
	return session.Session{SessionID: sessionID, UserID: 1, RoleID: 2, IsActive: true, ExpiresAt: time.Now().Add(time.Hour)}, nil
}
func (r *trackingSessionsRepo) GetSessionByRefreshTokenHash(ctx context.Context, rctx requestcontext.RequestContext, refreshTokenHash string) (session.Session, error) {
	return session.Session{SessionID: 10, UserID: 1, RoleID: 2, IsActive: true, ExpiresAt: time.Now().Add(time.Hour)}, nil
}
func (r *trackingSessionsRepo) RotateSessionRefreshTokenIfCurrent(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64, expectedHash, refreshTokenHash string, expiresAt time.Time) (bool, error) {
	return true, nil
}
func (r *trackingSessionsRepo) LogoutSession(ctx context.Context, rctx requestcontext.RequestContext, sessionID uint64) (bool, error) {
	r.logoutSessionID = sessionID
	return true, nil
}
func (r *trackingSessionsRepo) LogoutUserSessions(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (uint64, error) {
	r.logoutUserID = userID
	return 1, nil
}

type fakeUsersRepo struct {
	listFn   func(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, roleID uint64, st iamstatus.EntityStatus, delegatedAssignableOnly bool) ([]iamuser.User, pagination.Meta, error)
	getFn    func(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (iamuser.User, error)
	updateFn func(ctx context.Context, rctx requestcontext.RequestContext, userID uint64, patch iamuser.UserPatch) (iamuser.User, error)
}

func (f fakeUsersRepo) ListUsers(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, roleID uint64, st iamstatus.EntityStatus, delegatedAssignableOnly bool) ([]iamuser.User, pagination.Meta, error) {
	if f.listFn != nil {
		return f.listFn(ctx, rctx, p, roleID, st, delegatedAssignableOnly)
	}
	return nil, pagination.Meta{}, nil
}

func (f fakeUsersRepo) GetUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (iamuser.User, error) {
	if f.getFn != nil {
		return f.getFn(ctx, rctx, userID)
	}
	return iamuser.User{}, nil
}

func (fakeUsersRepo) CreateUser(context.Context, requestcontext.RequestContext, iamuser.User, string) (iamuser.User, error) {
	return iamuser.User{}, nil
}

func (f fakeUsersRepo) UpdateUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64, patch iamuser.UserPatch) (iamuser.User, error) {
	if f.updateFn != nil {
		return f.updateFn(ctx, rctx, userID, patch)
	}
	return iamuser.User{}, nil
}

func (fakeUsersRepo) DeleteUser(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	return false, nil
}

type fakeIdentityProvidersRepo struct {
	upsertFn func(ctx context.Context, rctx requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (iamidentityprovider.IdentityProvider, error)
}

func (f fakeIdentityProvidersRepo) GetIdentityProviderByProviderKey(context.Context, requestcontext.RequestContext, string) (iamidentityprovider.IdentityProvider, error) {
	return iamidentityprovider.IdentityProvider{}, nil
}

func (f fakeIdentityProvidersRepo) ListIdentityProviders(context.Context, requestcontext.RequestContext) ([]iamidentityprovider.IdentityProvider, error) {
	return nil, nil
}

func (f fakeIdentityProvidersRepo) UpsertIdentityProvider(ctx context.Context, rctx requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (iamidentityprovider.IdentityProvider, error) {
	if f.upsertFn != nil {
		return f.upsertFn(ctx, rctx, in)
	}
	return iamidentityprovider.IdentityProvider{ID: 1, ProviderKey: in.ProviderKey, Name: in.Name, Type: in.Type, IssuerURL: in.IssuerURL, Status: iamstatus.EntityStatusActive, AllowEmailLinking: true, AllowedEmailDomains: []string{"empresa.test"}}, nil
}

type fakeRolesRepo struct {
	getFn func(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (roleentity.Role, error)
}

func (f fakeRolesRepo) ListRoles(context.Context, requestcontext.RequestContext, pagination.Pagination, iamstatus.EntityStatus, bool) ([]roleentity.Role, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}

func (f fakeRolesRepo) GetRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (roleentity.Role, error) {
	if f.getFn != nil {
		return f.getFn(ctx, rctx, roleID)
	}
	return roleentity.Role{ID: roleID, Status: iamstatus.EntityStatusActive}, nil
}

func (fakeRolesRepo) CreateRole(context.Context, requestcontext.RequestContext, roleentity.Role) (roleentity.Role, error) {
	return roleentity.Role{}, nil
}

func (fakeRolesRepo) UpdateRole(context.Context, requestcontext.RequestContext, uint64, roleentity.RolePatch) (roleentity.Role, error) {
	return roleentity.Role{}, nil
}

func (fakeRolesRepo) DeleteRole(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	return false, nil
}

type fakeRBACInvalidator struct {
	roleIDs []uint64
}

func (f *fakeRBACInvalidator) InvalidateRoles(roleIDs ...uint64) {
	f.roleIDs = append(f.roleIDs, roleIDs...)
}

func (*fakeRBACInvalidator) InvalidateAll() {}

type fakeExternalIdentitiesRepo struct {
	listFn         func(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, filter externalidentityrepo.ListFilter) ([]iamexternalidentity.ExternalIdentity, pagination.Meta, error)
	getByIDFn      func(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID uint64) (iamexternalidentity.ExternalIdentity, error)
	getBySubjectFn func(ctx context.Context, rctx requestcontext.RequestContext, identityProviderID uint64, subject string) (iamexternalidentity.ExternalIdentity, error)
	getByUserFn    func(ctx context.Context, rctx requestcontext.RequestContext, identityProviderID, userID uint64) (iamexternalidentity.ExternalIdentity, error)
	upsertFn       func(ctx context.Context, rctx requestcontext.RequestContext, in externalidentityrepo.UpsertInput) (iamexternalidentity.ExternalIdentity, error)
}

func (f fakeExternalIdentitiesRepo) ListExternalIdentities(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, filter externalidentityrepo.ListFilter) ([]iamexternalidentity.ExternalIdentity, pagination.Meta, error) {
	if f.listFn != nil {
		return f.listFn(ctx, rctx, p, filter)
	}
	return nil, pagination.Meta{}, nil
}

func (f fakeExternalIdentitiesRepo) GetExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID uint64) (iamexternalidentity.ExternalIdentity, error) {
	if f.getByIDFn != nil {
		return f.getByIDFn(ctx, rctx, externalIdentityID)
	}
	return iamexternalidentity.ExternalIdentity{}, interfaces.ErrNotFound
}

func (f fakeExternalIdentitiesRepo) GetExternalIdentityByProviderSubject(ctx context.Context, rctx requestcontext.RequestContext, identityProviderID uint64, subject string) (iamexternalidentity.ExternalIdentity, error) {
	if f.getBySubjectFn != nil {
		return f.getBySubjectFn(ctx, rctx, identityProviderID, subject)
	}
	return iamexternalidentity.ExternalIdentity{}, interfaces.ErrNotFound
}

func (f fakeExternalIdentitiesRepo) GetExternalIdentityByProviderUser(ctx context.Context, rctx requestcontext.RequestContext, identityProviderID, userID uint64) (iamexternalidentity.ExternalIdentity, error) {
	if f.getByUserFn != nil {
		return f.getByUserFn(ctx, rctx, identityProviderID, userID)
	}
	return iamexternalidentity.ExternalIdentity{}, interfaces.ErrNotFound
}

func (f fakeExternalIdentitiesRepo) RebindExternalIdentity(context.Context, requestcontext.RequestContext, uint64, uint64, uint64) (iamexternalidentity.ExternalIdentity, error) {
	return iamexternalidentity.ExternalIdentity{}, nil
}

func (f fakeExternalIdentitiesRepo) DeleteExternalIdentity(context.Context, requestcontext.RequestContext, uint64, uint64) error {
	return nil
}

func (f fakeExternalIdentitiesRepo) UpsertExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, in externalidentityrepo.UpsertInput) (iamexternalidentity.ExternalIdentity, error) {
	if f.upsertFn != nil {
		return f.upsertFn(ctx, rctx, in)
	}
	return iamexternalidentity.ExternalIdentity{ID: 1, IdentityProviderID: in.IdentityProviderID, UserID: in.UserID, ExternalSubject: in.ExternalSubject}, nil
}

type fakeActivityLogsRepo struct {
	createFn func(ctx context.Context, rctx requestcontext.RequestContext, input activitylogrepo.CreateInput) (uint64, error)
}

func (f fakeActivityLogsRepo) Create(ctx context.Context, rctx requestcontext.RequestContext, input activitylogrepo.CreateInput) (uint64, error) {
	if f.createFn != nil {
		return f.createFn(ctx, rctx, input)
	}
	return 1, nil
}

func (f fakeActivityLogsRepo) List(ctx context.Context, rctx requestcontext.RequestContext, filter activitylogrepo.ListFilter, p pagination.Pagination) ([]activitylogrepo.ActivityLog, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}

type fakeSigner struct{}

func (fakeSigner) SignAccessToken(sessionID, userID, roleID uint64, ttl time.Duration, now time.Time) (string, time.Time, error) {
	return "access", now.Add(ttl), nil
}

type fakeLoginLockoutRepo struct {
	getStateFn     func(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, ipAddress string, now time.Time) (loginlockoutentity.State, error)
	registerFailFn func(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, ipAddress string, now time.Time, policy loginlockoutrepo.Policy) (loginlockoutentity.State, bool, error)
	clearStateFn   func(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, ipAddress string) error
}

func (f fakeLoginLockoutRepo) GetState(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, ipAddress string, now time.Time) (loginlockoutentity.State, error) {
	if f.getStateFn != nil {
		return f.getStateFn(ctx, rctx, usernameOrEmail, ipAddress, now)
	}
	return loginlockoutentity.State{}, nil
}

func (f fakeLoginLockoutRepo) RegisterFailure(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, ipAddress string, now time.Time, policy loginlockoutrepo.Policy) (loginlockoutentity.State, bool, error) {
	if f.registerFailFn != nil {
		return f.registerFailFn(ctx, rctx, usernameOrEmail, ipAddress, now, policy)
	}
	return loginlockoutentity.State{}, false, nil
}

func (f fakeLoginLockoutRepo) ClearState(ctx context.Context, rctx requestcontext.RequestContext, usernameOrEmail, ipAddress string) error {
	if f.clearStateFn != nil {
		return f.clearStateFn(ctx, rctx, usernameOrEmail, ipAddress)
	}
	return nil
}

func TestUsecase_Login(t *testing.T) {
	uc := Usecase{AuthUsers: fakeAuthUsersRepo{}, Sessions: fakeSessionsRepo{}, TokenSigner: fakeSigner{}, AccessTTL: 10 * time.Second, RefreshTTL: 10 * time.Second}
	res, err := uc.Login(context.Background(), requestcontext.RequestContext{}, "u", "p", "ip", "ua", time.Now())
	if err != nil || res.AccessToken == "" || res.RefreshToken == "" {
		t.Fatalf("unexpected res=%#v err=%v", res, err)
	}
}

func TestUsecase_LoginWithSSO(t *testing.T) {
	called := false
	uc := Usecase{
		IdentityProviders: fakeIdentityProvidersRepo{},
		ExternalIdentities: fakeExternalIdentitiesRepo{
			getBySubjectFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64, _ string) (iamexternalidentity.ExternalIdentity, error) {
				return iamexternalidentity.ExternalIdentity{}, interfaces.ErrNotFound
			},
			getByUserFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64, _ uint64) (iamexternalidentity.ExternalIdentity, error) {
				return iamexternalidentity.ExternalIdentity{}, interfaces.ErrNotFound
			},
		},
		Users: fakeUsersRepo{listFn: func(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, roleID uint64, st iamstatus.EntityStatus, _ bool) ([]iamuser.User, pagination.Meta, error) {
			if p.Query != "operador@empresa.test" {
				t.Fatalf("query=%q", p.Query)
			}
			if roleID != 0 {
				t.Fatalf("roleID=%d", roleID)
			}
			if st != iamstatus.EntityStatusActive {
				t.Fatalf("status=%q", st)
			}
			return []iamuser.User{{ID: 9, RoleID: 7, Status: iamstatus.EntityStatusActive, Email: "OPERADOR@empresa.test"}}, pagination.Meta{Total: 1}, nil
		}},
		Sessions:    fakeSessionsRepo{},
		TokenSigner: fakeSigner{},
		ActivityLogs: fakeActivityLogsRepo{createFn: func(_ context.Context, _ requestcontext.RequestContext, input activitylogrepo.CreateInput) (uint64, error) {
			if strings.HasPrefix(input.Action, "auth.sso.") {
				called = true
			}
			return 1, nil
		}},
		AccessTTL:  10 * time.Second,
		RefreshTTL: 10 * time.Second,
	}

	res, err := uc.LoginWithSSO(context.Background(), requestcontext.RequestContext{}, interfaces.SSOProviderDescriptor{ID: "oidc", Name: "OIDC", Type: "oidc", IssuerURL: "https://issuer.test"}, interfaces.SSOIdentity{ProviderID: "oidc", EmailVerified: true, Email: "operador@empresa.test", Subject: "sub-1", FullName: "Operador"}, "ip", "ua", time.Now())
	if err != nil {
		t.Fatalf("LoginWithSSO err=%v", err)
	}
	if res.UserID != 9 || res.SessionID == 0 || res.AccessToken == "" || res.RefreshToken == "" {
		t.Fatalf("unexpected res=%#v", res)
	}
	if !called {
		t.Fatalf("expected SSO success audit")
	}
}

func TestUsecase_LoginWithSSO_ReturnsUnauthorizedWhenUserIsNotMapped(t *testing.T) {
	called := false
	uc := Usecase{
		IdentityProviders:  fakeIdentityProvidersRepo{},
		ExternalIdentities: fakeExternalIdentitiesRepo{},
		Users: fakeUsersRepo{listFn: func(_ context.Context, _ requestcontext.RequestContext, _ pagination.Pagination, _ uint64, _ iamstatus.EntityStatus, _ bool) ([]iamuser.User, pagination.Meta, error) {
			return []iamuser.User{{ID: 9, RoleID: 7, Status: iamstatus.EntityStatusActive, Email: "outro@empresa.test"}}, pagination.Meta{Total: 1}, nil
		}},
		Sessions:    fakeSessionsRepo{},
		TokenSigner: fakeSigner{},
		ActivityLogs: fakeActivityLogsRepo{createFn: func(_ context.Context, _ requestcontext.RequestContext, input activitylogrepo.CreateInput) (uint64, error) {
			if input.Action == "auth.sso.denied" {
				called = true
			}
			return 1, nil
		}},
		AccessTTL:  10 * time.Second,
		RefreshTTL: 10 * time.Second,
	}

	_, err := uc.LoginWithSSO(context.Background(), requestcontext.RequestContext{}, interfaces.SSOProviderDescriptor{ID: "oidc", Name: "OIDC", IssuerURL: "https://issuer.test"}, interfaces.SSOIdentity{ProviderID: "oidc", EmailVerified: true, Email: "operador@empresa.test", Subject: "sub-1"}, "ip", "ua", time.Now())
	if !errors.Is(err, interfaces.ErrUnauthorized) {
		t.Fatalf("expected unauthorized, got %v", err)
	}
	if !called {
		t.Fatalf("expected SSO denied audit")
	}
}

func TestUsecase_LoginWithSSO_UsesExistingExplicitBinding(t *testing.T) {
	uc := Usecase{
		IdentityProviders: fakeIdentityProvidersRepo{upsertFn: func(_ context.Context, _ requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (iamidentityprovider.IdentityProvider, error) {
			return iamidentityprovider.IdentityProvider{ID: 11, ProviderKey: in.ProviderKey, Name: in.Name, Type: in.Type, IssuerURL: in.IssuerURL, Status: iamstatus.EntityStatusActive, AllowEmailLinking: false}, nil
		}},
		ExternalIdentities: fakeExternalIdentitiesRepo{
			getBySubjectFn: func(_ context.Context, _ requestcontext.RequestContext, identityProviderID uint64, subject string) (iamexternalidentity.ExternalIdentity, error) {
				return iamexternalidentity.ExternalIdentity{ID: 3, IdentityProviderID: identityProviderID, UserID: 9, ExternalSubject: subject}, nil
			},
		},
		Users: fakeUsersRepo{
			getFn: func(_ context.Context, _ requestcontext.RequestContext, userID uint64) (iamuser.User, error) {
				return iamuser.User{ID: userID, RoleID: 7, Status: iamstatus.EntityStatusActive, Email: "operador@empresa.test"}, nil
			},
		},
		Sessions:    fakeSessionsRepo{},
		TokenSigner: fakeSigner{},
		AccessTTL:   10 * time.Second,
		RefreshTTL:  10 * time.Second,
	}

	res, err := uc.LoginWithSSO(context.Background(), requestcontext.RequestContext{}, interfaces.SSOProviderDescriptor{ID: "oidc", Name: "OIDC", IssuerURL: "https://issuer.test"}, interfaces.SSOIdentity{ProviderID: "oidc", Subject: "sub-1"}, "ip", "ua", time.Now())
	if err != nil {
		t.Fatalf("LoginWithSSO err=%v", err)
	}
	if res.UserID != 9 {
		t.Fatalf("expected bound user, got %#v", res)
	}
}

func TestUsecase_LoginWithSSO_SyncsMappedRole(t *testing.T) {
	cache := &fakeRBACInvalidator{}

	uc := Usecase{
		IdentityProviders: fakeIdentityProvidersRepo{
			upsertFn: func(_ context.Context, _ requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (iamidentityprovider.IdentityProvider, error) {
				return iamidentityprovider.IdentityProvider{
					ID:                  11,
					ProviderKey:         in.ProviderKey,
					Name:                in.Name,
					Type:                in.Type,
					IssuerURL:           in.IssuerURL,
					Status:              iamstatus.EntityStatusActive,
					AllowEmailLinking:   true,
					AllowedEmailDomains: []string{"empresa.test"},
					SyncRole:            true,
					RoleClaimKey:        "groups",
					RoleMappings:        []iamidentityprovider.RoleClaimMapping{{ClaimValue: "VMS_ADMIN", RoleID: 11}},
				}, nil
			},
		},
		ExternalIdentities: fakeExternalIdentitiesRepo{
			getBySubjectFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64, _ string) (iamexternalidentity.ExternalIdentity, error) {
				return iamexternalidentity.ExternalIdentity{}, interfaces.ErrNotFound
			},
			getByUserFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64, _ uint64) (iamexternalidentity.ExternalIdentity, error) {
				return iamexternalidentity.ExternalIdentity{}, interfaces.ErrNotFound
			},
		},
		Users: fakeUsersRepo{
			listFn: func(_ context.Context, _ requestcontext.RequestContext, _ pagination.Pagination, _ uint64, _ iamstatus.EntityStatus, _ bool) ([]iamuser.User, pagination.Meta, error) {
				return []iamuser.User{{ID: 9, RoleID: 7, Status: iamstatus.EntityStatusActive, Email: "operador@empresa.test"}}, pagination.Meta{Total: 1}, nil
			},
			updateFn: func(_ context.Context, _ requestcontext.RequestContext, userID uint64, patch iamuser.UserPatch) (iamuser.User, error) {
				if userID != 9 {
					t.Fatalf("unexpected userID=%d", userID)
				}
				if patch.RoleID == nil || *patch.RoleID != 11 {
					t.Fatalf("expected role patch 11, got %#v", patch.RoleID)
				}
				return iamuser.User{ID: 9, RoleID: 11, Email: "operador@empresa.test", Status: iamstatus.EntityStatusActive}, nil
			},
		},
		Sessions:    fakeSessionsRepo{},
		TokenSigner: fakeSigner{},
		RBACCache:   cache,
		AccessTTL:   10 * time.Second,
		RefreshTTL:  10 * time.Second,
	}

	res, err := uc.LoginWithSSO(
		context.Background(),
		requestcontext.RequestContext{},
		interfaces.SSOProviderDescriptor{ID: "oidc", Name: "OIDC", IssuerURL: "https://issuer.test"},
		interfaces.SSOIdentity{
			ProviderID:    "oidc",
			EmailVerified: true,
			Email:         "operador@empresa.test",
			Subject:       "sub-1",
			Claims: map[string][]string{
				"groups": {"VMS_ADMIN"},
			},
		},
		"ip",
		"ua",
		time.Now(),
	)
	if err != nil {
		t.Fatalf("LoginWithSSO err=%v", err)
	}
	if res.UserID != 9 {
		t.Fatalf("expected user 9, got %#v", res)
	}
	if len(cache.roleIDs) != 2 || cache.roleIDs[0] != 7 || cache.roleIDs[1] != 11 {
		t.Fatalf("unexpected invalidated roles: %#v", cache.roleIDs)
	}
}

func TestUsecase_LoginWithSSO_SyncsConfiguredProfileFields(t *testing.T) {
	uc := Usecase{
		IdentityProviders: fakeIdentityProvidersRepo{
			upsertFn: func(_ context.Context, _ requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (iamidentityprovider.IdentityProvider, error) {
				return iamidentityprovider.IdentityProvider{
					ID:                  11,
					ProviderKey:         in.ProviderKey,
					Name:                in.Name,
					Type:                in.Type,
					IssuerURL:           in.IssuerURL,
					Status:              iamstatus.EntityStatusActive,
					AllowEmailLinking:   true,
					AllowedEmailDomains: []string{"empresa.test"},
					SyncEmail:           true,
					SyncFullName:        true,
					SyncRole:            false,
					DepartmentClaimKey:  "department",
				}, nil
			},
		},
		ExternalIdentities: fakeExternalIdentitiesRepo{
			getBySubjectFn: func(_ context.Context, _ requestcontext.RequestContext, providerID uint64, subject string) (iamexternalidentity.ExternalIdentity, error) {
				return iamexternalidentity.ExternalIdentity{ID: 1, IdentityProviderID: providerID, UserID: 9, ExternalSubject: subject}, nil
			},
			getByUserFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64, _ uint64) (iamexternalidentity.ExternalIdentity, error) {
				return iamexternalidentity.ExternalIdentity{}, interfaces.ErrNotFound
			},
		},
		Users: fakeUsersRepo{
			listFn: func(_ context.Context, _ requestcontext.RequestContext, _ pagination.Pagination, _ uint64, _ iamstatus.EntityStatus, _ bool) ([]iamuser.User, pagination.Meta, error) {
				return []iamuser.User{{ID: 9, RoleID: 7, Status: iamstatus.EntityStatusActive, Email: "operador@empresa.test"}}, pagination.Meta{Total: 1}, nil
			},
			getFn: func(_ context.Context, _ requestcontext.RequestContext, userID uint64) (iamuser.User, error) {
				return iamuser.User{
					ID:         userID,
					RoleID:     7,
					Email:      "antigo@empresa.test",
					FullName:   "Nome Antigo",
					Department: "old",
					Status:     iamstatus.EntityStatusActive,
				}, nil
			},
			updateFn: func(_ context.Context, _ requestcontext.RequestContext, userID uint64, patch iamuser.UserPatch) (iamuser.User, error) {
				if userID != 9 {
					t.Fatalf("unexpected userID=%d", userID)
				}
				if patch.Email == nil || *patch.Email != "operador@empresa.test" {
					t.Fatalf("expected email patch, got %#v", patch.Email)
				}
				if patch.FullName == nil || *patch.FullName != "Operador Atualizado" {
					t.Fatalf("expected full name patch, got %#v", patch.FullName)
				}
				if patch.Department == nil || *patch.Department != "security" {
					t.Fatalf("expected department patch, got %#v", patch.Department)
				}
				if patch.RoleID != nil {
					t.Fatalf("did not expect role patch, got %#v", patch.RoleID)
				}
				return iamuser.User{
					ID:         9,
					RoleID:     7,
					Email:      *patch.Email,
					FullName:   *patch.FullName,
					Department: *patch.Department,
					Status:     iamstatus.EntityStatusActive,
				}, nil
			},
		},
		Sessions:    fakeSessionsRepo{},
		TokenSigner: fakeSigner{},
		AccessTTL:   10 * time.Second,
		RefreshTTL:  10 * time.Second,
	}

	res, err := uc.LoginWithSSO(
		context.Background(),
		requestcontext.RequestContext{},
		interfaces.SSOProviderDescriptor{ID: "oidc", Name: "OIDC", IssuerURL: "https://issuer.test"},
		interfaces.SSOIdentity{
			ProviderID:    "oidc",
			EmailVerified: true,
			Email:         "operador@empresa.test",
			Subject:       "sub-1",
			FullName:      "Operador Atualizado",
			Claims: map[string][]string{
				"department": {"security"},
			},
		},
		"ip",
		"ua",
		time.Now(),
	)
	if err != nil {
		t.Fatalf("LoginWithSSO err=%v", err)
	}
	if res.UserID != 9 {
		t.Fatalf("expected user 9, got %#v", res)
	}
}

func TestUsecase_LoginWithSSO_DoesNotSyncRoleWhenProviderDisablesRoleSync(t *testing.T) {
	uc := Usecase{
		IdentityProviders: fakeIdentityProvidersRepo{
			upsertFn: func(_ context.Context, _ requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (iamidentityprovider.IdentityProvider, error) {
				return iamidentityprovider.IdentityProvider{
					ID:                  11,
					ProviderKey:         in.ProviderKey,
					Name:                in.Name,
					Type:                in.Type,
					IssuerURL:           in.IssuerURL,
					Status:              iamstatus.EntityStatusActive,
					AllowEmailLinking:   true,
					AllowedEmailDomains: []string{"empresa.test"},
					SyncRole:            false,
					RoleClaimKey:        "groups",
					RoleMappings:        []iamidentityprovider.RoleClaimMapping{{ClaimValue: "VMS_ADMIN", RoleID: 11}},
				}, nil
			},
		},
		ExternalIdentities: fakeExternalIdentitiesRepo{
			getBySubjectFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64, _ string) (iamexternalidentity.ExternalIdentity, error) {
				return iamexternalidentity.ExternalIdentity{}, interfaces.ErrNotFound
			},
			getByUserFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64, _ uint64) (iamexternalidentity.ExternalIdentity, error) {
				return iamexternalidentity.ExternalIdentity{}, interfaces.ErrNotFound
			},
		},
		Users: fakeUsersRepo{
			listFn: func(_ context.Context, _ requestcontext.RequestContext, _ pagination.Pagination, _ uint64, _ iamstatus.EntityStatus, _ bool) ([]iamuser.User, pagination.Meta, error) {
				return []iamuser.User{{ID: 9, RoleID: 7, Status: iamstatus.EntityStatusActive, Email: "operador@empresa.test"}}, pagination.Meta{Total: 1}, nil
			},
			getFn: func(_ context.Context, _ requestcontext.RequestContext, userID uint64) (iamuser.User, error) {
				return iamuser.User{ID: userID, RoleID: 7, Email: "operador@empresa.test", Status: iamstatus.EntityStatusActive}, nil
			},
			updateFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64, patch iamuser.UserPatch) (iamuser.User, error) {
				if patch.RoleID != nil {
					t.Fatalf("did not expect role sync when SyncRole=false")
				}
				return iamuser.User{}, nil
			},
		},
		Sessions:    fakeSessionsRepo{},
		TokenSigner: fakeSigner{},
		AccessTTL:   10 * time.Second,
		RefreshTTL:  10 * time.Second,
	}

	res, err := uc.LoginWithSSO(
		context.Background(),
		requestcontext.RequestContext{},
		interfaces.SSOProviderDescriptor{ID: "oidc", Name: "OIDC", IssuerURL: "https://issuer.test"},
		interfaces.SSOIdentity{
			ProviderID:    "oidc",
			EmailVerified: true,
			Email:         "operador@empresa.test",
			Subject:       "sub-1",
			Claims: map[string][]string{
				"groups": {"VMS_ADMIN"},
			},
		},
		"ip",
		"ua",
		time.Now(),
	)
	if err != nil {
		t.Fatalf("LoginWithSSO err=%v", err)
	}
	if res.UserID != 9 {
		t.Fatalf("expected user 9, got %#v", res)
	}
}

func TestUsecase_LoginWithSSO_DeniesEmailBootstrapWhenProviderIsStrict(t *testing.T) {
	uc := Usecase{
		IdentityProviders: fakeIdentityProvidersRepo{
			upsertFn: func(_ context.Context, _ requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (iamidentityprovider.IdentityProvider, error) {
				return iamidentityprovider.IdentityProvider{
					ID:                11,
					ProviderKey:       in.ProviderKey,
					Name:              in.Name,
					Type:              in.Type,
					IssuerURL:         in.IssuerURL,
					Status:            iamstatus.EntityStatusActive,
					AllowEmailLinking: false,
				}, nil
			},
		},
		ExternalIdentities: fakeExternalIdentitiesRepo{
			getBySubjectFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64, _ string) (iamexternalidentity.ExternalIdentity, error) {
				return iamexternalidentity.ExternalIdentity{}, interfaces.ErrNotFound
			},
		},
		Users: fakeUsersRepo{
			listFn: func(_ context.Context, _ requestcontext.RequestContext, _ pagination.Pagination, _ uint64, _ iamstatus.EntityStatus, _ bool) ([]iamuser.User, pagination.Meta, error) {
				return []iamuser.User{{ID: 9, RoleID: 7, Status: iamstatus.EntityStatusActive, Email: "operador@empresa.test"}}, pagination.Meta{Total: 1}, nil
			},
		},
		Sessions:    fakeSessionsRepo{},
		TokenSigner: fakeSigner{},
		AccessTTL:   10 * time.Second,
		RefreshTTL:  10 * time.Second,
	}

	_, err := uc.LoginWithSSO(
		context.Background(),
		requestcontext.RequestContext{},
		interfaces.SSOProviderDescriptor{ID: "oidc", Name: "OIDC", IssuerURL: "https://issuer.test"},
		interfaces.SSOIdentity{ProviderID: "oidc", EmailVerified: true, Email: "operador@empresa.test", Subject: "sub-1"},
		"ip",
		"ua",
		time.Now(),
	)
	if !errors.Is(err, interfaces.ErrUnauthorized) {
		t.Fatalf("expected unauthorized, got %v", err)
	}
}

func TestUsecase_LoginWithSSO_DeniesEmailWhenDomainIsNotAllowed(t *testing.T) {
	uc := Usecase{
		IdentityProviders: fakeIdentityProvidersRepo{
			upsertFn: func(_ context.Context, _ requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (iamidentityprovider.IdentityProvider, error) {
				return iamidentityprovider.IdentityProvider{
					ID:                  11,
					ProviderKey:         in.ProviderKey,
					Name:                in.Name,
					Type:                in.Type,
					IssuerURL:           in.IssuerURL,
					Status:              iamstatus.EntityStatusActive,
					AllowEmailLinking:   true,
					AllowedEmailDomains: []string{"empresa.test"},
				}, nil
			},
		},
		ExternalIdentities: fakeExternalIdentitiesRepo{},
		Users: fakeUsersRepo{
			listFn: func(_ context.Context, _ requestcontext.RequestContext, _ pagination.Pagination, _ uint64, _ iamstatus.EntityStatus, _ bool) ([]iamuser.User, pagination.Meta, error) {
				return []iamuser.User{{ID: 9, RoleID: 7, Status: iamstatus.EntityStatusActive, Email: "operador@outra.test"}}, pagination.Meta{Total: 1}, nil
			},
		},
		Sessions:    fakeSessionsRepo{},
		TokenSigner: fakeSigner{},
		AccessTTL:   10 * time.Second,
		RefreshTTL:  10 * time.Second,
	}

	_, err := uc.LoginWithSSO(
		context.Background(),
		requestcontext.RequestContext{},
		interfaces.SSOProviderDescriptor{ID: "oidc", Name: "OIDC", IssuerURL: "https://issuer.test"},
		interfaces.SSOIdentity{ProviderID: "oidc", EmailVerified: true, Email: "operador@outra.test", Subject: "sub-1"},
		"ip",
		"ua",
		time.Now(),
	)
	if !errors.Is(err, interfaces.ErrUnauthorized) {
		t.Fatalf("expected unauthorized, got %v", err)
	}
}

func TestUsecase_LoginWithSSO_DeniesWhenRequiredClaimsAreNotSatisfied(t *testing.T) {
	uc := Usecase{
		IdentityProviders: fakeIdentityProvidersRepo{
			upsertFn: func(_ context.Context, _ requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (iamidentityprovider.IdentityProvider, error) {
				return iamidentityprovider.IdentityProvider{
					ID:                  11,
					ProviderKey:         in.ProviderKey,
					Name:                in.Name,
					Type:                in.Type,
					IssuerURL:           in.IssuerURL,
					Status:              iamstatus.EntityStatusActive,
					AllowEmailLinking:   true,
					AllowedEmailDomains: []string{"empresa.test"},
					RequiredClaims: []iamidentityprovider.RequiredClaim{
						{ClaimKey: "groups", AllowedValues: []string{"VMS_ADMIN"}},
						{ClaimKey: "department", AllowedValues: []string{"security"}},
					},
				}, nil
			},
		},
		ExternalIdentities: fakeExternalIdentitiesRepo{},
		Users: fakeUsersRepo{
			listFn: func(_ context.Context, _ requestcontext.RequestContext, _ pagination.Pagination, _ uint64, _ iamstatus.EntityStatus, _ bool) ([]iamuser.User, pagination.Meta, error) {
				return []iamuser.User{{ID: 9, RoleID: 7, Status: iamstatus.EntityStatusActive, Email: "operador@empresa.test"}}, pagination.Meta{Total: 1}, nil
			},
		},
		Sessions:    fakeSessionsRepo{},
		TokenSigner: fakeSigner{},
		AccessTTL:   10 * time.Second,
		RefreshTTL:  10 * time.Second,
	}

	_, err := uc.LoginWithSSO(
		context.Background(),
		requestcontext.RequestContext{},
		interfaces.SSOProviderDescriptor{ID: "oidc", Name: "OIDC", IssuerURL: "https://issuer.test"},
		interfaces.SSOIdentity{
			ProviderID:    "oidc",
			EmailVerified: true,
			Email:         "operador@empresa.test",
			Subject:       "sub-1",
			Claims: map[string][]string{
				"groups":     {"VMS_OPERATIONS"},
				"department": {"security"},
			},
		},
		"ip",
		"ua",
		time.Now(),
	)
	if !errors.Is(err, interfaces.ErrUnauthorized) {
		t.Fatalf("expected unauthorized, got %v", err)
	}
}

func TestUsecase_Login_returnsLockedErrorWhenStateAlreadyActive(t *testing.T) {
	uc := Usecase{
		AuthUsers: fakeAuthUsersRepo{},
		LoginLockouts: fakeLoginLockoutRepo{getStateFn: func(_ context.Context, _ requestcontext.RequestContext, _, _ string, _ time.Time) (loginlockoutentity.State, error) {
			return loginlockoutentity.State{Active: true, RetryAfter: 2 * time.Minute}, nil
		}},
		Sessions:                  fakeSessionsRepo{},
		TokenSigner:               fakeSigner{},
		AccessTTL:                 10 * time.Second,
		RefreshTTL:                10 * time.Second,
		LoginLockoutEnabled:       true,
		LoginLockoutThreshold:     5,
		LoginLockoutWindowSeconds: 300,
		LoginLockoutBaseSeconds:   60,
		LoginLockoutMaxSeconds:    1800,
	}

	_, err := uc.Login(context.Background(), requestcontext.RequestContext{}, "u", "p", "ip", "ua", time.Now())
	if !errors.Is(err, ErrLoginLocked) {
		t.Fatalf("expected ErrLoginLocked, got %v", err)
	}
}

func TestUsecase_Login_registersFailureAndLocksWhenThresholdReached(t *testing.T) {
	uc := Usecase{
		AuthUsers: fakeAuthUsersRepo{
			authenticateFn: func(_ context.Context, _ requestcontext.RequestContext, _, _ string) (authuser.AuthUser, error) {
				return authuser.AuthUser{}, interfaces.ErrUnauthorized
			},
		},
		LoginLockouts: fakeLoginLockoutRepo{
			registerFailFn: func(_ context.Context, _ requestcontext.RequestContext, _, _ string, _ time.Time, policy loginlockoutrepo.Policy) (loginlockoutentity.State, bool, error) {
				if policy.Threshold != 5 {
					t.Fatalf("threshold=%d", policy.Threshold)
				}
				return loginlockoutentity.State{Active: true, RetryAfter: time.Minute}, true, nil
			},
		},
		Sessions:                  fakeSessionsRepo{},
		TokenSigner:               fakeSigner{},
		AccessTTL:                 10 * time.Second,
		RefreshTTL:                10 * time.Second,
		LoginLockoutEnabled:       true,
		LoginLockoutThreshold:     5,
		LoginLockoutWindowSeconds: 300,
		LoginLockoutBaseSeconds:   60,
		LoginLockoutMaxSeconds:    1800,
	}

	_, err := uc.Login(context.Background(), requestcontext.RequestContext{}, "u", "bad", "ip", "ua", time.Now())
	if !errors.Is(err, ErrLoginLocked) {
		t.Fatalf("expected ErrLoginLocked, got %v", err)
	}
}

func TestUsecase_Login_clearsLockoutOnSuccess(t *testing.T) {
	cleared := false

	uc := Usecase{
		AuthUsers: fakeAuthUsersRepo{},
		LoginLockouts: fakeLoginLockoutRepo{
			clearStateFn: func(_ context.Context, _ requestcontext.RequestContext, usernameOrEmail, ipAddress string) error {
				cleared = true
				if usernameOrEmail != "u" || ipAddress != "ip" {
					t.Fatalf("unexpected scope username=%q ip=%q", usernameOrEmail, ipAddress)
				}
				return nil
			},
		},
		Sessions:                  fakeSessionsRepo{},
		TokenSigner:               fakeSigner{},
		AccessTTL:                 10 * time.Second,
		RefreshTTL:                10 * time.Second,
		LoginLockoutEnabled:       true,
		LoginLockoutThreshold:     5,
		LoginLockoutWindowSeconds: 300,
		LoginLockoutBaseSeconds:   60,
		LoginLockoutMaxSeconds:    1800,
	}

	_, err := uc.Login(context.Background(), requestcontext.RequestContext{}, "u", "p", "ip", "ua", time.Now())
	if err != nil {
		t.Fatalf("Login err=%v", err)
	}
	if !cleared {
		t.Fatalf("expected lockout state to be cleared")
	}
}

func TestUsecase_Logout_prefersCurrentSession(t *testing.T) {
	sessions := &trackingSessionsRepo{}
	uc := Usecase{Sessions: sessions}

	if err := uc.Logout(context.Background(), requestcontext.RequestContext{}, 7, 22); err != nil {
		t.Fatalf("Logout err=%v", err)
	}
	if sessions.logoutSessionID != 22 {
		t.Fatalf("logoutSessionID=%d want 22", sessions.logoutSessionID)
	}
	if sessions.logoutUserID != 0 {
		t.Fatalf("logoutUserID=%d want 0", sessions.logoutUserID)
	}
}

func TestUsecase_Logout_fallsBackToAllSessionsWithoutSessionID(t *testing.T) {
	sessions := &trackingSessionsRepo{}
	uc := Usecase{Sessions: sessions}

	if err := uc.Logout(context.Background(), requestcontext.RequestContext{}, 7, 0); err != nil {
		t.Fatalf("Logout err=%v", err)
	}
	if sessions.logoutUserID != 7 {
		t.Fatalf("logoutUserID=%d want 7", sessions.logoutUserID)
	}
	if sessions.logoutSessionID != 0 {
		t.Fatalf("logoutSessionID=%d want 0", sessions.logoutSessionID)
	}
}

func TestUsecase_Login_recordsPersistentAuditOnSuccess(t *testing.T) {
	called := false
	uc := Usecase{
		AuthUsers: fakeAuthUsersRepo{},
		Sessions:  fakeSessionsRepo{},
		ActivityLogs: fakeActivityLogsRepo{createFn: func(_ context.Context, rctx requestcontext.RequestContext, input activitylogrepo.CreateInput) (uint64, error) {
			called = true
			if input.Action != "auth.login.success" {
				t.Fatalf("action=%q", input.Action)
			}
			if input.UserID != 1 || input.ResourceID != 10 || input.SessionID != "10" {
				t.Fatalf("unexpected audit identity: %#v", input)
			}
			if input.IPAddress != "ip" || input.UserAgent != "ua" {
				t.Fatalf("unexpected origin: %#v", input)
			}
			if rctx.CorrelationID != "cid-1" {
				t.Fatalf("correlation_id=%q", rctx.CorrelationID)
			}
			var details map[string]any
			if err := json.Unmarshal([]byte(input.DetailsJSON), &details); err != nil {
				t.Fatalf("details_json: %v", err)
			}
			if details["username_or_email"] != "user" {
				t.Fatalf("username_or_email=%v", details["username_or_email"])
			}
			return 1, nil
		}},
		TokenSigner: fakeSigner{},
		AccessTTL:   10 * time.Second,
		RefreshTTL:  10 * time.Second,
	}

	res, err := uc.Login(context.Background(), requestcontext.RequestContext{CorrelationID: "cid-1"}, "user", "p", "ip", "ua", time.Now())
	if err != nil {
		t.Fatalf("Login err=%v", err)
	}
	if !called {
		t.Fatalf("expected audit log to be written")
	}
	if res.UserID != 1 || res.SessionID != 10 {
		t.Fatalf("unexpected result identity: %#v", res)
	}
}

func TestUsecase_Login_recordsDeniedAudit(t *testing.T) {
	called := false
	uc := Usecase{
		AuthUsers: fakeAuthUsersRepo{
			authenticateFn: func(_ context.Context, _ requestcontext.RequestContext, _, _ string) (authuser.AuthUser, error) {
				return authuser.AuthUser{}, interfaces.ErrUnauthorized
			},
		},
		Sessions: fakeSessionsRepo{},
		ActivityLogs: fakeActivityLogsRepo{createFn: func(_ context.Context, _ requestcontext.RequestContext, input activitylogrepo.CreateInput) (uint64, error) {
			called = true
			if input.Action != "auth.login.denied" || input.ResourceType != "auth" {
				t.Fatalf("unexpected audit input: %#v", input)
			}
			return 1, nil
		}},
		TokenSigner: fakeSigner{},
		AccessTTL:   10 * time.Second,
		RefreshTTL:  10 * time.Second,
	}

	_, err := uc.Login(context.Background(), requestcontext.RequestContext{}, "user", "bad", "ip", "ua", time.Now())
	if !errors.Is(err, interfaces.ErrUnauthorized) {
		t.Fatalf("expected unauthorized, got %v", err)
	}
	if !called {
		t.Fatalf("expected denied audit")
	}
}

func TestUsecase_Refresh_recordsSuccessAudit(t *testing.T) {
	called := false
	uc := Usecase{
		Sessions: fakeSessionsRepo{},
		ActivityLogs: fakeActivityLogsRepo{createFn: func(_ context.Context, _ requestcontext.RequestContext, input activitylogrepo.CreateInput) (uint64, error) {
			called = true
			if input.Action != "auth.refresh.success" || input.ResourceID != 10 || input.SessionID != "10" {
				t.Fatalf("unexpected audit input: %#v", input)
			}
			return 1, nil
		}},
		TokenSigner: fakeSigner{},
		AccessTTL:   10 * time.Second,
		RefreshTTL:  10 * time.Second,
	}

	res, err := uc.Refresh(context.Background(), requestcontext.RequestContext{IP: "ip", UserAgent: "ua"}, "refresh", time.Now())
	if err != nil {
		t.Fatalf("Refresh err=%v", err)
	}
	if !called {
		t.Fatalf("expected refresh audit")
	}
	if res.SessionID != 10 || res.UserID != 1 {
		t.Fatalf("unexpected refresh result: %#v", res)
	}
}

func TestUsecase_Logout_recordsCurrentSessionAudit(t *testing.T) {
	called := false
	sessions := &trackingSessionsRepo{}
	uc := Usecase{
		Sessions: sessions,
		ActivityLogs: fakeActivityLogsRepo{createFn: func(_ context.Context, _ requestcontext.RequestContext, input activitylogrepo.CreateInput) (uint64, error) {
			called = true
			if input.Action != "auth.logout.current_session" || input.ResourceID != 22 || input.SessionID != "22" {
				t.Fatalf("unexpected audit input: %#v", input)
			}
			return 1, nil
		}},
	}

	if err := uc.Logout(context.Background(), requestcontext.RequestContext{}, 7, 22); err != nil {
		t.Fatalf("Logout err=%v", err)
	}
	if !called {
		t.Fatalf("expected logout audit")
	}
}
