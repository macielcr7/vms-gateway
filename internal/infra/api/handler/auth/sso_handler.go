package auth

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	identityprovider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func (h Handler) GetV1AuthSsoProviders(c *gin.Context) {
	h.ctx.ServePublicNoRateLimitJSON(c, "auth.sso.providers", func(r *http.Request) (int, any, *middleware.HTTPError) {
		descriptors, httpErr := h.listPublicSSOProviderDescriptors(r)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		items := make([]openapi.AuthSsoProvider, 0, len(descriptors))
		for _, descriptor := range descriptors {
			items = append(items, openapi.AuthSsoProvider{
				Id:       descriptor.ID,
				Name:     descriptor.Name,
				StartUrl: "/v1/auth/sso/" + url.PathEscape(descriptor.ID) + "/start?return_to=%2F",
			})
		}
		return http.StatusOK, openapi.AuthSsoProviderListResponse{Items: items}, nil
	})
}

func (h Handler) GetV1AuthSsoProviderIdStart(c *gin.Context, providerId string, params openapi.GetV1AuthSsoProviderIdStartParams) {
	handler := h.ctx.Mw.WrapPublicNoRateLimit("auth.sso.start", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		provider, httpErr := h.resolveSSOProvider(r, strings.TrimSpace(providerId))
		if httpErr != nil {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL("unavailable"), http.StatusFound)
			return
		}
		if provider == nil {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL("not_configured"), http.StatusFound)
			return
		}

		state, err := generateSSORandomToken(32)
		if err != nil {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL("unavailable"), http.StatusFound)
			return
		}
		verifier, err := generateSSORandomToken(64)
		if err != nil {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL("unavailable"), http.StatusFound)
			return
		}
		nonce, err := generateSSORandomToken(32)
		if err != nil {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL("unavailable"), http.StatusFound)
			return
		}

		returnTo := "/"
		if params.ReturnTo != nil {
			returnTo = normalizeSSOReturnTo(*params.ReturnTo)
		}
		payload := ssoStatePayload{
			ProviderID:   provider.Descriptor().ID,
			State:        state,
			CodeVerifier: verifier,
			Nonce:        nonce,
			ReturnTo:     returnTo,
			ExpiresAt:    time.Now().UTC().Add(time.Duration(h.ctx.Cfg.AuthSSOStateTTLSeconds) * time.Second),
		}
		if err := writeSSOStateCookie(w, h.ctx.Cfg, payload); err != nil {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL("unavailable"), http.StatusFound)
			return
		}

		redirectURL, err := provider.AuthorizationURL(r.Context(), state, ssoCodeChallenge(verifier), nonce)
		if err != nil {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL(ssoErrorCodeFromErr(err)), http.StatusFound)
			return
		}

		http.Redirect(w, r, redirectURL, http.StatusFound)
	}))
	handler.ServeHTTP(c.Writer, c.Request)
}

func (h Handler) GetV1AuthSsoProviderIdCallback(c *gin.Context, providerId string, params openapi.GetV1AuthSsoProviderIdCallbackParams) {
	handler := h.ctx.Mw.WrapPublicNoRateLimit("auth.sso.callback", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		provider, httpErr := h.resolveSSOProvider(r, strings.TrimSpace(providerId))
		if httpErr != nil {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL("unavailable"), http.StatusFound)
			return
		}
		if provider == nil {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL("not_configured"), http.StatusFound)
			return
		}

		payload, ok := readSSOStateCookie(r, h.ctx.Cfg)
		if !ok || !strings.EqualFold(payload.ProviderID, provider.Descriptor().ID) {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL("invalid_state"), http.StatusFound)
			return
		}

		if params.Error != nil && strings.TrimSpace(*params.Error) != "" {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL(strings.TrimSpace(*params.Error)), http.StatusFound)
			return
		}
		if params.Code == nil || strings.TrimSpace(*params.Code) == "" || params.State == nil || strings.TrimSpace(*params.State) == "" {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL("callback_failed"), http.StatusFound)
			return
		}
		if strings.TrimSpace(payload.State) != strings.TrimSpace(*params.State) {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL("invalid_state"), http.StatusFound)
			return
		}

		identity, err := provider.ExchangeCode(r.Context(), strings.TrimSpace(*params.Code), payload.CodeVerifier, payload.Nonce)
		if err != nil {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL(ssoErrorCodeFromErr(err)), http.StatusFound)
			return
		}

		res, err := h.ctx.Deps.AuthUC.LoginWithSSO(
			r.Context(),
			middleware.RequestContext(r),
			provider.Descriptor(),
			identity,
			middleware.ClientIP(r),
			r.UserAgent(),
			time.Now().UTC(),
		)
		if err != nil {
			clearSSOStateCookie(w, h.ctx.Cfg)
			http.Redirect(w, r, ssoFailureRedirectURL(ssoErrorCodeFromErr(err)), http.StatusFound)
			return
		}

		writeAuthCookies(w, h.ctx.Cfg, res.AccessToken, res.RefreshToken)
		clearSSOStateCookie(w, h.ctx.Cfg)
		http.Redirect(w, r, normalizeSSOReturnTo(payload.ReturnTo), http.StatusFound)
	}))
	handler.ServeHTTP(c.Writer, c.Request)
}

func (h Handler) listPublicSSOProviderDescriptors(r *http.Request) ([]interfaces.SSOProviderDescriptor, *middleware.HTTPError) {
	items, available, httpErr := h.listPersistedIdentityProviders(r)
	if httpErr != nil {
		return nil, httpErr
	}

	seen := make(map[string]struct{}, len(items))
	out := make([]interfaces.SSOProviderDescriptor, 0, len(items)+1)
	for _, item := range items {
		key := normalizedProviderKey(item.ProviderKey)
		seen[key] = struct{}{}
		if !isRuntimeEnabledIdentityProvider(item) {
			continue
		}
		out = append(out, descriptorFromIdentityProvider(item))
	}

	if !available {
		if descriptor, ok := h.bootstrapProviderDescriptor(); ok {
			out = append(out, descriptor)
		}
		return out, nil
	}

	if descriptor, ok := h.bootstrapProviderDescriptor(); ok {
		if _, exists := seen[normalizedProviderKey(descriptor.ID)]; !exists {
			out = append(out, descriptor)
		}
	}

	return out, nil
}

func (h Handler) resolveSSOProvider(r *http.Request, providerID string) (interfaces.SSOProvider, *middleware.HTTPError) {
	providerID = strings.TrimSpace(providerID)
	if providerID == "" {
		return nil, nil
	}

	item, err := h.ctx.Deps.IamUC.GetIdentityProviderByProviderKey(r.Context(), middleware.RequestContext(r), providerID)
	if err == nil {
		if !isRuntimeEnabledIdentityProvider(item) {
			return nil, nil
		}
		return h.buildProvider(item), nil
	}
	if err != nil && err != interfaces.ErrNotFound && err != interfaces.ErrUnavailable {
		return nil, middleware.MapError(err)
	}

	if provider, ok := h.bootstrapProvider(providerID); ok {
		return provider, nil
	}
	return nil, nil
}

func (h Handler) listPersistedIdentityProviders(r *http.Request) ([]identityprovider.IdentityProvider, bool, *middleware.HTTPError) {
	items, err := h.ctx.Deps.IamUC.ListIdentityProviders(r.Context(), middleware.RequestContext(r))
	if err != nil {
		if err == interfaces.ErrUnavailable {
			return nil, false, nil
		}
		return nil, false, middleware.MapError(err)
	}
	return items, true, nil
}

func (h Handler) buildProvider(item identityprovider.IdentityProvider) interfaces.SSOProvider {
	if h.ctx.Deps.SSOProviderFactory == nil {
		return nil
	}
	return h.ctx.Deps.SSOProviderFactory.Build(interfaces.SSOProviderConfig{
		ID:           item.ProviderKey,
		Name:         item.Name,
		Type:         item.Type,
		IssuerURL:    item.IssuerURL,
		ClientID:     item.ClientID,
		ClientSecret: item.ClientSecret,
		RedirectURL:  item.RedirectURL,
		Scopes:       item.Scopes,
	})
}

func (h Handler) bootstrapProvider(providerID string) (interfaces.SSOProvider, bool) {
	if h.ctx.Deps.SSOProvider != nil && h.ctx.Deps.SSOProvider.Enabled() {
		descriptor := h.ctx.Deps.SSOProvider.Descriptor()
		if strings.EqualFold(strings.TrimSpace(descriptor.ID), strings.TrimSpace(providerID)) {
			return h.ctx.Deps.SSOProvider, true
		}
	}

	config := h.ctx.Deps.SSOBootstrapConfig
	if config == nil || h.ctx.Deps.SSOProviderFactory == nil {
		return nil, false
	}
	if !strings.EqualFold(strings.TrimSpace(config.ID), strings.TrimSpace(providerID)) {
		return nil, false
	}
	provider := h.ctx.Deps.SSOProviderFactory.Build(*config)
	if provider == nil || !provider.Enabled() {
		return nil, false
	}
	return provider, true
}

func (h Handler) bootstrapProviderDescriptor() (interfaces.SSOProviderDescriptor, bool) {
	if h.ctx.Deps.SSOProvider != nil && h.ctx.Deps.SSOProvider.Enabled() {
		return h.ctx.Deps.SSOProvider.Descriptor(), true
	}
	config := h.ctx.Deps.SSOBootstrapConfig
	if config == nil || h.ctx.Deps.SSOProviderFactory == nil {
		return interfaces.SSOProviderDescriptor{}, false
	}
	provider := h.ctx.Deps.SSOProviderFactory.Build(*config)
	if provider == nil || !provider.Enabled() {
		return interfaces.SSOProviderDescriptor{}, false
	}
	return provider.Descriptor(), true
}

func descriptorFromIdentityProvider(item identityprovider.IdentityProvider) interfaces.SSOProviderDescriptor {
	return interfaces.SSOProviderDescriptor{
		ID:        item.ProviderKey,
		Name:      effectiveProviderName(item.Name, item.ProviderKey),
		Type:      defaultProviderType(item.Type),
		IssuerURL: item.IssuerURL,
	}
}

func isRuntimeEnabledIdentityProvider(item identityprovider.IdentityProvider) bool {
	return item.Status == iamstatus.EntityStatusActive &&
		strings.EqualFold(defaultProviderType(item.Type), "oidc") &&
		strings.TrimSpace(item.IssuerURL) != "" &&
		strings.TrimSpace(item.ClientID) != "" &&
		strings.TrimSpace(item.ClientSecret) != "" &&
		strings.TrimSpace(item.RedirectURL) != ""
}

func effectiveProviderName(name, fallback string) string {
	name = strings.TrimSpace(name)
	if name != "" {
		return name
	}
	return strings.TrimSpace(fallback)
}

func defaultProviderType(providerType string) string {
	providerType = strings.ToLower(strings.TrimSpace(providerType))
	if providerType == "" {
		return "oidc"
	}
	return providerType
}

func normalizedProviderKey(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func ssoFailureRedirectURL(code string) string {
	return "/login?sso_error=" + url.QueryEscape(strings.TrimSpace(code))
}

func ssoErrorCodeFromErr(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, interfaces.ErrUnauthorized), errors.Is(err, interfaces.ErrForbidden):
		return "access_denied"
	case errors.Is(err, interfaces.ErrUnavailable):
		return "unavailable"
	case errors.Is(err, interfaces.ErrInvalidArgument):
		return "invalid_request"
	default:
		return "callback_failed"
	}
}
