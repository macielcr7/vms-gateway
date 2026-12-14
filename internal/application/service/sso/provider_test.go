package sso

import (
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	identityprovider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
)

func TestEffectiveProviderAppliesBootstrapOnlyToActiveMatchingMetadata(t *testing.T) {
	base := identityprovider.IdentityProvider{
		ProviderKey: "corporate", IssuerURL: "https://issuer.test", MetadataOnly: true, Status: iamstatus.EntityStatusActive,
		AllowEmailLinking: true, RequiredClaims: []identityprovider.RequiredClaim{{ClaimKey: "group", AllowedValues: []string{"operator"}}},
	}
	bootstrap := interfaces.SSOProviderConfig{
		ID: "corporate", IssuerURL: "https://issuer.test", ClientID: "env-client", ClientSecret: "env-secret",
		RedirectURL: "https://panel.test/callback", AllowedEmailDomains: []string{"env.test"},
	}
	for _, tc := range []struct {
		name     string
		mutate   func(*identityprovider.IdentityProvider, *interfaces.SSOProviderConfig)
		fallback bool
		linking  bool
		domain   string
	}{
		{name: "first login metadata inherits environment domains", fallback: true, linking: true, domain: "env.test"},
		{name: "stored domains take precedence", mutate: func(p *identityprovider.IdentityProvider, _ *interfaces.SSOProviderConfig) {
			p.AllowedEmailDomains = []string{"stored.test"}
		}, fallback: true, linking: true, domain: "stored.test"},
		{name: "explicit email opt-out", mutate: func(p *identityprovider.IdentityProvider, _ *interfaces.SSOProviderConfig) {
			p.AllowEmailLinking = false
		}, fallback: true},
		{name: "no configured domains", mutate: func(_ *identityprovider.IdentityProvider, cfg *interfaces.SSOProviderConfig) {
			cfg.AllowedEmailDomains = nil
		}, fallback: true},
		{name: "inactive", mutate: func(p *identityprovider.IdentityProvider, _ *interfaces.SSOProviderConfig) {
			p.Status = iamstatus.EntityStatusInactive
		}},
		{name: "managed row", mutate: func(p *identityprovider.IdentityProvider, _ *interfaces.SSOProviderConfig) {
			p.MetadataOnly = false
		}},
		{name: "partial credentials", mutate: func(p *identityprovider.IdentityProvider, _ *interfaces.SSOProviderConfig) {
			p.RedirectURL = "https://other.test/callback"
		}},
		{name: "different issuer", mutate: func(_ *identityprovider.IdentityProvider, cfg *interfaces.SSOProviderConfig) {
			cfg.IssuerURL += "/"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item, cfg := base, bootstrap
			if tc.mutate != nil {
				tc.mutate(&item, &cfg)
			}
			effective, fromBootstrap := EffectiveProvider(item, &cfg)
			if fromBootstrap != tc.fallback || len(effective.RequiredClaims) != 1 {
				t.Fatalf("fallback=%v claims=%v", fromBootstrap, effective.RequiredClaims)
			}
			if !tc.fallback {
				if effective.ClientSecret != "" {
					t.Fatal("environment credentials leaked into a nonmatching record")
				}
				return
			}
			if effective.ClientSecret != cfg.ClientSecret || effective.AllowEmailLinking != tc.linking || !RuntimeEnabled(effective) {
				t.Fatalf("unexpected config for matching metadata: runtime=%v, linking=%v", RuntimeEnabled(effective), effective.AllowEmailLinking)
			}
			if tc.domain != "" && (len(effective.AllowedEmailDomains) != 1 || effective.AllowedEmailDomains[0] != tc.domain) {
				t.Fatalf("unexpected domains %v", effective.AllowedEmailDomains)
			}
		})
	}
}
