package iam

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	ssoservice "github.com/macielcr7/vms-gateway/internal/application/service/sso"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	externalidentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/external_identity"
	identityprovider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	externalidentityrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/external_identity"
	identityproviderrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/identity_provider"
)

// EnsureExternalIdentityTarget checks the actor's delegated scope even on idempotent replays.
func (u Usecase) EnsureExternalIdentityTarget(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) error {
	target, err := u.ensureUserManageable(ctx, rctx, userID)
	if err != nil {
		return err
	}
	if target.Status != iamstatus.EntityStatusActive {
		return interfaces.ErrInvalidArgument
	}
	return nil
}

// CreateExternalIdentity records an explicit binding without simulating a successful login.
func (u Usecase) CreateExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, providerKey, subject string, userID uint64) (externalidentity.ExternalIdentity, error) {
	var empty externalidentity.ExternalIdentity
	if u.ExternalIdentities == nil {
		return empty, interfaces.ErrUnavailable
	}
	if !providerKeyPattern.MatchString(providerKey) || strings.TrimSpace(subject) == "" || utf8.RuneCountInString(subject) > 255 || strings.IndexFunc(subject, unicode.IsControl) >= 0 {
		return empty, interfaces.ErrInvalidArgument
	}
	if err := u.EnsureExternalIdentityTarget(ctx, rctx, userID); err != nil {
		return empty, err
	}
	provider, err := u.providerForBinding(ctx, rctx, providerKey)
	if err != nil {
		return empty, err
	}
	if provider.ID == 0 || provider.IssuerURL == "" {
		return empty, interfaces.ErrConflict
	}
	item, err := u.ExternalIdentities.UpsertExternalIdentity(ctx, rctx, externalidentityrepo.UpsertInput{
		CreateOnly: true, IdentityProviderID: provider.ID, ExpectedIssuer: provider.IssuerURL, UserID: userID, ExternalSubject: subject,
	})
	if err != nil {
		return empty, err
	}
	u.recordIAMAudit(ctx, rctx, activitylogrepo.CreateInput{
		UserID: rctx.UserID, Action: "iam.external_identity.created", ResourceType: "external_identity", ResourceID: item.ID,
		DetailsJSON: mustMarshalAuditDetails(map[string]any{"external_identity_id": item.ID, "provider_key": provider.ProviderKey, "user_id": userID}),
		IPAddress:   rctx.IP, UserAgent: rctx.UserAgent,
	})
	return item, nil
}

// A strict environment provider needs a local ID before its first login.
// Save only its issuer and metadata. Never copy the environment secret into the database.
func (u Usecase) providerForBinding(ctx context.Context, rctx requestcontext.RequestContext, key string) (identityprovider.IdentityProvider, error) {
	item, err := u.GetIdentityProviderByProviderKey(ctx, rctx, key)
	cfg := u.SSOBootstrapConfig
	first := errors.Is(err, interfaces.ErrNotFound) && cfg != nil && strings.EqualFold(key, cfg.ID)
	if first {
		item, err = u.IdentityProviders.UpsertIdentityProvider(ctx, rctx, identityproviderrepo.UpsertInput{
			ProviderKey: cfg.ID, Name: cfg.Name, Type: cfg.Type, IssuerURL: cfg.IssuerURL,
			Status: iamstatus.EntityStatusActive, AllowEmailLinking: true,
		})
	}
	if err != nil {
		return identityprovider.IdentityProvider{}, err
	}
	if first || item.MetadataOnly {
		effective, ok := ssoservice.EffectiveProvider(item, cfg)
		if !ok || !ssoservice.RuntimeEnabled(effective) {
			return identityprovider.IdentityProvider{}, interfaces.ErrConflict
		}
	}
	return item, nil
}
