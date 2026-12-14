package ssooidc

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"

	oidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/application/service/sso"
)

type Config struct {
	Enabled      bool
	ProviderID   string
	ProviderName string
	IssuerURL    string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	Scopes       []string
	// TrustedHosts allows exact HTTPS authorities to resolve to private addresses.
	TrustedHosts []string
}

type Provider struct {
	cfg     Config
	network *oidcNetwork

	mu       sync.Mutex
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
	oauth2   *oauth2.Config
}

func New(cfg Config) *Provider {
	cfg.ProviderID = strings.TrimSpace(cfg.ProviderID)
	if cfg.ProviderID == "" {
		cfg.ProviderID = "oidc"
	}
	cfg.ProviderName = strings.TrimSpace(cfg.ProviderName)
	if cfg.ProviderName == "" {
		cfg.ProviderName = "Entrar com SSO"
	}
	cfg.IssuerURL = strings.TrimSpace(cfg.IssuerURL)
	cfg.ClientID = strings.TrimSpace(cfg.ClientID)
	cfg.ClientSecret = strings.TrimSpace(cfg.ClientSecret)
	cfg.RedirectURL = strings.TrimSpace(cfg.RedirectURL)
	cfg.Scopes = normalizeScopes(cfg.Scopes)
	return &Provider{cfg: cfg, network: newOIDCNetwork(cfg.TrustedHosts)}
}

func (p *Provider) Enabled() bool {
	if p == nil || !p.cfg.Enabled || p.cfg.ClientID == "" || p.cfg.ClientSecret == "" || !sso.ValidCallbackURL(p.cfg.RedirectURL) {
		return false
	}
	_, err := issuerEndpoint(p.cfg.IssuerURL)
	return err == nil && slices.Contains(p.cfg.Scopes, oidc.ScopeOpenID)
}

func (p *Provider) Descriptor() interfaces.SSOProviderDescriptor {
	if p == nil {
		return interfaces.SSOProviderDescriptor{}
	}
	return interfaces.SSOProviderDescriptor{
		ID:        p.cfg.ProviderID,
		Name:      p.cfg.ProviderName,
		Type:      "oidc",
		IssuerURL: p.cfg.IssuerURL,
	}
}

func (p *Provider) AuthorizationURL(ctx context.Context, state, codeChallenge, nonce string) (string, error) {
	if !p.Enabled() {
		return "", interfaces.ErrUnavailable
	}
	if strings.TrimSpace(state) == "" || strings.TrimSpace(codeChallenge) == "" || strings.TrimSpace(nonce) == "" {
		return "", interfaces.ErrInvalidArgument
	}
	if err := p.ensure(ctx); err != nil {
		return "", err
	}
	endpoint, err := endpointURL(p.oauth2.Endpoint.AuthURL)
	if err != nil || p.network.validateEndpoint(ctx, endpoint) != nil {
		return "", fmt.Errorf("%w: oidc authorization endpoint unavailable", interfaces.ErrUnavailable)
	}
	return p.oauth2.AuthCodeURL(
		state,
		oauth2.SetAuthURLParam("code_challenge", codeChallenge),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
		oidc.Nonce(nonce),
	), nil
}

func (p *Provider) ExchangeCode(ctx context.Context, code, verifier, nonce string) (interfaces.SSOIdentity, error) {
	if !p.Enabled() {
		return interfaces.SSOIdentity{}, interfaces.ErrUnavailable
	}
	if strings.TrimSpace(code) == "" || strings.TrimSpace(verifier) == "" || strings.TrimSpace(nonce) == "" {
		return interfaces.SSOIdentity{}, interfaces.ErrInvalidArgument
	}
	if err := p.ensure(ctx); err != nil {
		return interfaces.SSOIdentity{}, err
	}
	ctx = oidc.ClientContext(ctx, p.network.client)

	token, err := p.oauth2.Exchange(ctx, code, oauth2.SetAuthURLParam("code_verifier", verifier))
	if err != nil {
		return interfaces.SSOIdentity{}, interfaces.ErrUnauthorized
	}

	rawIDToken, _ := token.Extra("id_token").(string)
	if strings.TrimSpace(rawIDToken) == "" {
		return interfaces.SSOIdentity{}, interfaces.ErrUnauthorized
	}

	idToken, err := p.verifier.Verify(ctx, rawIDToken)
	if err != nil || idToken.Issuer != p.cfg.IssuerURL || idToken.Subject == "" ||
		subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(nonce)) != 1 {
		return interfaces.SSOIdentity{}, interfaces.ErrUnauthorized
	}

	rawClaims := make(map[string]any)
	if err := idToken.Claims(&rawClaims); err != nil {
		return interfaces.SSOIdentity{}, interfaces.ErrUnauthorized
	}
	email := claimString(rawClaims["email"])
	emailVerified, verificationPresent := rawClaims["email_verified"].(bool)
	verificationPresent = email != "" && verificationPresent
	userInfo, err := p.provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
	if err == nil {
		if userInfo.Subject != idToken.Subject {
			return interfaces.SSOIdentity{}, interfaces.ErrUnauthorized
		}
		userInfoClaims := make(map[string]any)
		if err := userInfo.Claims(&userInfoClaims); err == nil {
			infoEmail := claimString(userInfoClaims["email"])
			infoEmailVerified, infoVerificationPresent := userInfoClaims["email_verified"].(bool)
			if email == "" {
				email = infoEmail
				emailVerified = infoEmailVerified
				verificationPresent = infoEmail != "" && infoVerificationPresent
			} else if !verificationPresent && email == infoEmail {
				emailVerified = infoEmailVerified
				verificationPresent = infoVerificationPresent
			}
			rawClaims = mergeSSOClaims(rawClaims, userInfoClaims)
		}
	}
	rawClaims["email"] = email
	if verificationPresent {
		rawClaims["email_verified"] = emailVerified
	} else {
		delete(rawClaims, "email_verified")
	}

	return interfaces.SSOIdentity{
		ProviderID:    p.cfg.ProviderID,
		Subject:       idToken.Subject,
		Email:         email,
		FullName:      claimString(rawClaims["name"]),
		EmailVerified: verificationPresent && emailVerified,
		Claims:        extractStringClaims(rawClaims),
	}, nil
}

func (p *Provider) ensure(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, oidcHTTPTimeout)
	defer cancel()
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.provider != nil && p.verifier != nil && p.oauth2 != nil {
		return nil
	}

	issuer, err := issuerEndpoint(p.cfg.IssuerURL)
	if err != nil || p.network.validateEndpoint(ctx, issuer) != nil {
		return fmt.Errorf("%w: oidc issuer unavailable", interfaces.ErrUnavailable)
	}
	ctx = oidc.ClientContext(ctx, p.network.client)
	provider, err := oidc.NewProvider(ctx, p.cfg.IssuerURL)
	if err != nil {
		return fmt.Errorf("%w: oidc discovery failed", interfaces.ErrUnavailable)
	}
	endpoints := provider.Endpoint()
	var discovery struct {
		JWKSURL string `json:"jwks_uri"`
	}
	if err := provider.Claims(&discovery); err != nil {
		return fmt.Errorf("%w: oidc discovery returned invalid metadata", interfaces.ErrUnavailable)
	}
	urls := []string{endpoints.AuthURL, endpoints.TokenURL, discovery.JWKSURL}
	if userInfoURL := provider.UserInfoEndpoint(); userInfoURL != "" {
		urls = append(urls, userInfoURL)
	}
	for _, rawURL := range urls {
		endpoint, err := endpointURL(rawURL)
		if err != nil || p.network.validateEndpoint(ctx, endpoint) != nil {
			return fmt.Errorf("%w: oidc discovery returned an unavailable endpoint", interfaces.ErrUnavailable)
		}
	}

	p.provider = provider
	p.verifier = provider.Verifier(&oidc.Config{ClientID: p.cfg.ClientID})
	p.oauth2 = &oauth2.Config{
		ClientID:     p.cfg.ClientID,
		ClientSecret: p.cfg.ClientSecret,
		Endpoint:     endpoints,
		RedirectURL:  p.cfg.RedirectURL,
		Scopes:       p.cfg.Scopes,
	}

	return nil
}

func issuerEndpoint(raw string) (*url.URL, error) {
	endpoint, err := endpointURL(raw)
	if err != nil || endpoint.ForceQuery || endpoint.RawQuery != "" {
		return nil, errUnsafeOIDCEndpoint
	}
	return endpoint, nil
}

// CheckConnection validates discovery and the published endpoints used by the gateway.
func (p *Provider) CheckConnection(ctx context.Context) error {
	if !p.Enabled() {
		return interfaces.ErrUnavailable
	}
	return p.ensure(ctx)
}

// ConnectionChecker probes OIDC discovery with the same network policy as login.
type ConnectionChecker struct {
	TrustedHosts []string
}

// CheckConnection validates discovery with a fresh provider.
func (c ConnectionChecker) CheckConnection(ctx context.Context, config interfaces.SSOProviderConfig) error {
	return New(toConfig(config, c.TrustedHosts)).CheckConnection(ctx)
}

func normalizeScopes(scopes []string) []string {
	if len(scopes) == 0 {
		return []string{oidc.ScopeOpenID, "profile", "email"}
	}
	out := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		scope = strings.TrimSpace(scope)
		if scope == "" {
			continue
		}
		out = append(out, scope)
	}
	if len(out) == 0 {
		return []string{oidc.ScopeOpenID, "profile", "email"}
	}
	return out
}

func mergeSSOClaims(base, extra map[string]any) map[string]any {
	if len(extra) == 0 {
		return base
	}
	if base == nil {
		base = make(map[string]any, len(extra))
	}
	for key, value := range extra {
		if _, exists := base[key]; exists {
			continue
		}
		base[key] = value
	}
	return base
}

func extractStringClaims(raw map[string]any) map[string][]string {
	if len(raw) == 0 {
		return nil
	}
	out := make(map[string][]string, len(raw))
	for key, value := range raw {
		values := claimValues(value)
		if len(values) == 0 {
			continue
		}
		out[strings.TrimSpace(key)] = values
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func claimString(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	default:
		return ""
	}
}

func claimValues(value any) []string {
	switch typed := value.(type) {
	case string:
		typed = strings.TrimSpace(typed)
		if typed == "" {
			return nil
		}
		return []string{typed}
	case []string:
		return normalizeClaimValues(typed)
	case []any:
		items := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := claimStringLike(item); text != "" {
				items = append(items, text)
			}
		}
		return normalizeClaimValues(items)
	default:
		if text := claimStringLike(typed); text != "" {
			return []string{text}
		}
		return nil
	}
}

func claimStringLike(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case float64:
		return strings.TrimSpace(fmt.Sprintf("%.0f", typed))
	default:
		return ""
	}
}

func normalizeClaimValues(items []string) []string {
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
