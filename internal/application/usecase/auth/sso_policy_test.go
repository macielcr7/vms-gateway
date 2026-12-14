package auth

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	iamexternalidentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/external_identity"
	iamidentityprovider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	iamuser "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	externalidentityrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/external_identity"
	identityproviderrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/identity_provider"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

func TestLoginWithSSODenialsPreserveProfileAndMinimizeAuditDetails(t *testing.T) {
	for _, tc := range []struct {
		name         string
		reason       string
		verified     bool
		domains      []string
		boundSubject string
		userStatus   iamstatus.EntityStatus
		syncRole     bool
		bindingError error
	}{
		{name: "no verified email", reason: "identity_not_admitted", domains: []string{"company.test"}},
		{name: "no allowed domains", reason: "identity_not_admitted", verified: true},
		{name: "domain rejected", reason: "email_domain_not_allowed", verified: true, domains: []string{"other.test"}},
		{name: "external subject differs exactly", reason: "identity_not_admitted", boundSubject: "subject-opaque"},
		{name: "inactive user", reason: "identity_not_admitted", boundSubject: "Subject-Opaque", userStatus: iamstatus.EntityStatusInactive},
		{name: "role policy denied", reason: "role_mapping_not_satisfied", boundSubject: "Subject-Opaque", syncRole: true},
		{name: "binding changed concurrently", reason: "binding_changed", boundSubject: "Subject-Opaque", bindingError: interfaces.ErrConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			activity := []activitylogrepo.CreateInput{}
			uc := Usecase{
				IdentityProviders: fakeIdentityProvidersRepo{upsertFn: func(_ context.Context, _ requestcontext.RequestContext, in identityproviderrepo.UpsertInput) (iamidentityprovider.IdentityProvider, error) {
					return iamidentityprovider.IdentityProvider{
						ID: 1, ProviderKey: in.ProviderKey, Type: "oidc", IssuerURL: in.IssuerURL, Status: iamstatus.EntityStatusActive,
						AllowEmailLinking: true, AllowedEmailDomains: tc.domains, SyncFullName: true, SyncEmail: true, SyncRole: tc.syncRole,
						RoleClaimKey: "groups", RoleMappings: []iamidentityprovider.RoleClaimMapping{{ClaimValue: "required-group", RoleID: 7}},
					}, nil
				}},
				ExternalIdentities: fakeExternalIdentitiesRepo{
					getBySubjectFn: func(context.Context, requestcontext.RequestContext, uint64, string) (iamexternalidentity.ExternalIdentity, error) {
						if tc.boundSubject == "" {
							return iamexternalidentity.ExternalIdentity{}, interfaces.ErrNotFound
						}
						return iamexternalidentity.ExternalIdentity{ID: 7, UserID: 9, ExternalSubject: tc.boundSubject}, nil
					},
					upsertFn: func(_ context.Context, _ requestcontext.RequestContext, in externalidentityrepo.UpsertInput) (iamexternalidentity.ExternalIdentity, error) {
						if tc.bindingError == nil {
							t.Fatal("login wrote an external identity after a denial")
						}
						if in.ExpectedExternalIdentityID != 7 {
							t.Fatalf("login should require the resolved binding, got ID %d", in.ExpectedExternalIdentityID)
						}
						return iamexternalidentity.ExternalIdentity{}, tc.bindingError
					},
				},
				Users: fakeUsersRepo{
					listFn: func(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, iamstatus.EntityStatus, bool) ([]iamuser.User, pagination.Meta, error) {
						t.Fatal("login queried users for an ineligible automatic email link")
						return nil, pagination.Meta{}, nil
					},
					getFn: func(context.Context, requestcontext.RequestContext, uint64) (iamuser.User, error) {
						status := tc.userStatus
						if status == "" {
							status = iamstatus.EntityStatusActive
						}
						return iamuser.User{ID: 9, RoleID: 5, Status: status, FullName: "Original"}, nil
					},
					updateFn: func(context.Context, requestcontext.RequestContext, uint64, iamuser.UserPatch) (iamuser.User, error) {
						t.Fatal("denied login changed the local profile")
						return iamuser.User{}, nil
					},
				},
				ActivityLogs: fakeActivityLogsRepo{createFn: func(_ context.Context, _ requestcontext.RequestContext, input activitylogrepo.CreateInput) (uint64, error) {
					activity = append(activity, input)
					return 1, nil
				}},
				Sessions: fakeSessionsRepo{}, TokenSigner: fakeSigner{},
			}
			identity := interfaces.SSOIdentity{
				ProviderID: "corporate", Subject: "Subject-Opaque", Email: "operator@company.test", EmailVerified: tc.verified,
				FullName: "Fixture Operator", Claims: map[string][]string{"groups": {"sensitive-group"}},
			}
			res, err := uc.LoginWithSSO(context.Background(), requestcontext.RequestContext{},
				interfaces.SSOProviderDescriptor{ID: "corporate", Type: "oidc", IssuerURL: "https://issuer.test"}, identity, "ip", "ua", time.Now())
			if !errors.Is(err, interfaces.ErrUnauthorized) || res.SessionID != 0 {
				t.Fatalf("expected denial, got %#v, err=%v", res, err)
			}
			if len(activity) != 1 || activity[0].Action != "auth.sso.denied" {
				t.Fatalf("expected a denial event, got %#v", activity)
			}
			var details map[string]any
			if err := json.Unmarshal([]byte(activity[0].DetailsJSON), &details); err != nil || len(details) != 2 ||
				details["provider_id"] != "corporate" || details["reason"] != tc.reason {
				t.Fatalf("unexpected audit details %q", activity[0].DetailsJSON)
			}
		})
	}
}
