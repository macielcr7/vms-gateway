package sso

import (
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	identityprovider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
)

// EffectiveProvider fills connection fields from the environment for the bootstrap metadata record.
func EffectiveProvider(item identityprovider.IdentityProvider, bootstrap *interfaces.SSOProviderConfig) (identityprovider.IdentityProvider, bool) {
	item.Normalize()
	if !item.MetadataOnly || item.ClientID != "" || item.ClientSecret != "" || item.RedirectURL != "" ||
		item.Status != iamstatus.EntityStatusActive || item.Type != "oidc" || bootstrap == nil ||
		!strings.EqualFold(item.ProviderKey, strings.TrimSpace(bootstrap.ID)) ||
		item.IssuerURL == "" || item.IssuerURL != strings.TrimSpace(bootstrap.IssuerURL) {
		return item, false
	}

	item.ClientID = strings.TrimSpace(bootstrap.ClientID)
	item.ClientSecret = strings.TrimSpace(bootstrap.ClientSecret)
	item.RedirectURL = strings.TrimSpace(bootstrap.RedirectURL)
	if len(item.Scopes) == 0 {
		item.Scopes = bootstrap.Scopes
	}
	if item.AllowEmailLinking && len(item.AllowedEmailDomains) == 0 {
		item.AllowedEmailDomains = bootstrap.AllowedEmailDomains
	}
	item.Normalize()
	item.AllowEmailLinking = item.AllowEmailLinking && len(item.AllowedEmailDomains) > 0
	return item, true
}

// RuntimeEnabled reports whether the active provider has the fields and scopes needed for login.
func RuntimeEnabled(item identityprovider.IdentityProvider) bool {
	item.Normalize()
	return !item.CredentialUnavailable && item.Status == iamstatus.EntityStatusActive && item.Type == "oidc" &&
		ValidIssuerURL(item.IssuerURL) && item.ClientID != "" && item.ClientSecret != "" && ValidCallbackURL(item.RedirectURL) &&
		(len(item.Scopes) == 0 || slices.Contains(item.Scopes, "openid"))
}

// ValidIssuerURL reports whether the issuer uses an absolute HTTPS URL.
func ValidIssuerURL(raw string) bool {
	parsed := connectionURL(raw)
	return parsed != nil && parsed.Scheme == "https"
}

// ValidCallbackURL permits HTTPS and local HTTP callback URLs.
func ValidCallbackURL(raw string) bool {
	parsed := connectionURL(raw)
	if parsed == nil {
		return false
	}
	if parsed.Scheme == "https" {
		return true
	}
	host := parsed.Hostname()
	address, _ := netip.ParseAddr(host)
	return parsed.Scheme == "http" && (strings.EqualFold(host, "localhost") || address.Unmap().IsLoopback())
}

func connectionURL(raw string) *url.URL {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Opaque != "" || parsed.User != nil || parsed.Hostname() == "" || strings.ContainsAny(raw, "?#\\") {
		return nil
	}
	if strings.ContainsAny(parsed.Hostname(), "*%") || strings.HasSuffix(parsed.Host, ":") {
		return nil
	}
	if port := parsed.Port(); port != "" {
		num, err := strconv.ParseUint(port, 10, 16)
		if err != nil || num == 0 {
			return nil
		}
	}
	return parsed
}
