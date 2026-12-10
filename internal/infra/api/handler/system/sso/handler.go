package sso

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	identityprovider "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/identity_provider"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	externalidentityrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/external_identity"
	identityproviderrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/identity_provider"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

type upsertProviderRequestDTO struct {
	ProviderKey         string                     `json:"provider_key" valid:"stringlength(1|64)"`
	Name                string                     `json:"name" valid:"required,stringlength(1|100)"`
	Status              string                     `json:"status" valid:"required,in(active|inactive)"`
	IssuerURL           string                     `json:"issuer_url" valid:"required,stringlength(1|255)"`
	ClientID            string                     `json:"client_id" valid:"required,stringlength(1|191)"`
	ClientSecret        *string                    `json:"client_secret,omitempty"`
	RedirectURL         string                     `json:"redirect_url" valid:"required,stringlength(1|255)"`
	Scopes              []string                   `json:"scopes"`
	AllowEmailLinking   *bool                      `json:"allow_email_linking,omitempty"`
	AllowedEmailDomains []string                   `json:"allowed_email_domains"`
	RequiredClaims      []providerRequiredClaimDTO `json:"required_claims"`
	SyncEmail           *bool                      `json:"sync_email,omitempty"`
	SyncFullName        *bool                      `json:"sync_full_name,omitempty"`
	SyncRole            *bool                      `json:"sync_role,omitempty"`
	DepartmentClaimKey  *string                    `json:"department_claim_key,omitempty"`
	RoleClaimKey        string                     `json:"role_claim_key" valid:"stringlength(0|100)"`
	DefaultRoleID       *uint64                    `json:"default_role_id,omitempty"`
	RoleMappings        []providerRoleMappingDTO   `json:"role_mappings"`
}

type rebindExternalIdentityRequestDTO struct {
	UserID uint64 `json:"user_id" valid:"required"`
}

type providerRoleMappingDTO struct {
	ClaimValue string `json:"claim_value" valid:"required,stringlength(1|191)"`
	RoleID     uint64 `json:"role_id" valid:"required"`
}

type providerRequiredClaimDTO struct {
	ClaimKey      string   `json:"claim_key" valid:"required,stringlength(1|100)"`
	AllowedValues []string `json:"allowed_values"`
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (h Handler) GetV1SystemSsoIdentityProviders(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "system.sso.providers.list", "sso.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		items, httpErr := h.listProviders(r)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		out := make([]openapi.SystemSsoIdentityProvider, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPIIdentityProvider(item, isRuntimeEnabled(item)))
		}
		return http.StatusOK, openapi.SystemSsoIdentityProviderListResponse{Items: out}, nil
	})
}

func (h Handler) PostV1SystemSsoIdentityProviders(c *gin.Context) {
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: h.authorizeProviderRoleReplay}
	h.ctx.ServeAuthJSON(c, "system.sso.providers.create", "sso.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.sso.providers.create", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req upsertProviderRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			req.ProviderKey = strings.TrimSpace(req.ProviderKey)
			if req.ProviderKey == "" {
				return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "invalid_request", Message: "provider_key is required"}
			}
			if req.ClientSecret == nil || strings.TrimSpace(*req.ClientSecret) == "" {
				return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "invalid_request", Message: "client_secret is required"}
			}

			item, httpErr := h.upsertProvider(r, req.ProviderKey, req)
			if httpErr != nil {
				return 0, nil, httpErr
			}
			return http.StatusCreated, openapi.SystemSsoIdentityProviderResponse{Data: toOpenAPIIdentityProvider(item, isRuntimeEnabled(item))}, nil
		}),
	)
}

func (h Handler) PatchV1SystemSsoIdentityProvidersProviderKey(c *gin.Context, providerKey string) {
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: h.authorizeProviderRoleReplay}
	h.ctx.ServeAuthJSON(c, "system.sso.providers.update", "sso.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.sso.providers.update", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req upsertProviderRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			item, httpErr := h.upsertProvider(r, providerKey, req)
			if httpErr != nil {
				return 0, nil, httpErr
			}
			return http.StatusOK, openapi.SystemSsoIdentityProviderResponse{Data: toOpenAPIIdentityProvider(item, isRuntimeEnabled(item))}, nil
		}),
	)
}

func (h Handler) GetV1SystemSsoExternalIdentities(c *gin.Context, params openapi.GetV1SystemSsoExternalIdentitiesParams) {
	h.ctx.ServeAuthJSON(c, "system.sso.external_identities.list", "sso.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var order *string
		if params.Order != nil {
			value := strings.TrimSpace(string(*params.Order))
			order = &value
		}
		p, httpErr := shared.PaginationFromParams(params.Page, params.PerPage, params.Sort, order, params.Q)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		var identityProviderID uint64
		if params.ProviderKey != nil && strings.TrimSpace(*params.ProviderKey) != "" {
			item, err := h.ctx.Deps.IamUC.GetIdentityProviderByProviderKey(r.Context(), middleware.RequestContext(r), strings.TrimSpace(*params.ProviderKey))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			identityProviderID = item.ID
		}

		items, meta, err := h.ctx.Deps.IamUC.ListExternalIdentities(r.Context(), middleware.RequestContext(r), p, externalidentityrepo.ListFilter{
			IdentityProviderID: identityProviderID,
			Query:              p.Query,
		})
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.SystemSsoExternalIdentity, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPIExternalIdentity(item))
		}
		return http.StatusOK, openapi.SystemSsoExternalIdentityListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) DeleteV1SystemSsoExternalIdentitiesExternalIdentityId(c *gin.Context, externalIdentityId int64) {
	h.ctx.ServeAuthJSON(c, "system.sso.external_identities.delete", "sso.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if externalIdentityId <= 0 {
			return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "external_identity_id is required"}
		}
		if err := h.ctx.Deps.IamUC.DeleteExternalIdentity(r.Context(), middleware.RequestContext(r), uint64(externalIdentityId)); err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, openapi.DeleteResponse{Deleted: true}, nil
	})
}

func (h Handler) PostV1SystemSsoExternalIdentitiesExternalIdentityIdRebind(c *gin.Context, externalIdentityId int64) {
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, _ json.RawMessage) *middleware.HTTPError {
		var req rebindExternalIdentityRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return httpErr
		}
		_, err := h.ctx.Deps.IamUC.EnsureExternalIdentityRebindAllowed(r.Context(), middleware.RequestContext(r), uint64(externalIdentityId), req.UserID)
		return middleware.MapError(err)
	}}
	h.ctx.ServeAuthJSON(c, "system.sso.external_identities.rebind", "sso.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "system.sso.external_identities.rebind", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if externalIdentityId <= 0 {
				return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "external_identity_id is required"}
			}

			var req rebindExternalIdentityRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if httpErr := shared.ValidateStruct(&req); httpErr != nil {
				return 0, nil, httpErr
			}

			item, err := h.ctx.Deps.IamUC.RebindExternalIdentity(r.Context(), middleware.RequestContext(r), uint64(externalIdentityId), req.UserID)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, openapi.SystemSsoExternalIdentityResponse{Data: toOpenAPIExternalIdentity(item)}, nil
		}),
	)
}

func (h Handler) authorizeProviderRoleReplay(r *http.Request, _ json.RawMessage) *middleware.HTTPError {
	var req upsertProviderRequestDTO
	if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
		return httpErr
	}
	err := h.ctx.Deps.IamUC.ValidateIdentityProviderRoleConfig(r.Context(), middleware.RequestContext(r), defaultRoleIDFromPtr(req.DefaultRoleID), normalizeProviderRoleMappings(req.RoleMappings))
	return middleware.MapError(err)
}

func (h Handler) upsertProvider(r *http.Request, providerKey string, req upsertProviderRequestDTO) (identityprovider.IdentityProvider, *middleware.HTTPError) {
	req.Name = strings.TrimSpace(req.Name)
	req.Status = strings.ToLower(strings.TrimSpace(req.Status))
	req.IssuerURL = strings.TrimSpace(req.IssuerURL)
	req.ClientID = strings.TrimSpace(req.ClientID)
	req.RedirectURL = strings.TrimSpace(req.RedirectURL)
	req.RoleClaimKey = strings.TrimSpace(req.RoleClaimKey)
	if req.DepartmentClaimKey != nil {
		value := strings.TrimSpace(*req.DepartmentClaimKey)
		req.DepartmentClaimKey = &value
	}
	req.Scopes = normalizeScopes(req.Scopes)
	req.AllowedEmailDomains = normalizeAllowedEmailDomains(req.AllowedEmailDomains)
	req.RequiredClaims = normalizeRequiredClaims(req.RequiredClaims)
	if req.ClientSecret != nil {
		value := strings.TrimSpace(*req.ClientSecret)
		req.ClientSecret = &value
	}
	if httpErr := shared.ValidateStruct(&req); httpErr != nil {
		return identityprovider.IdentityProvider{}, httpErr
	}

	item, err := h.ctx.Deps.IamUC.UpsertIdentityProvider(r.Context(), middleware.RequestContext(r), identityproviderrepo.UpsertInput{
		ProviderKey:                   strings.TrimSpace(providerKey),
		Name:                          req.Name,
		Type:                          "oidc",
		IssuerURL:                     req.IssuerURL,
		ClientID:                      req.ClientID,
		ClientSecret:                  req.ClientSecret,
		RedirectURL:                   req.RedirectURL,
		Scopes:                        req.Scopes,
		AllowEmailLinking:             allowEmailLinkingFromPtr(req.AllowEmailLinking),
		AllowedEmailDomains:           req.AllowedEmailDomains,
		RequiredClaims:                normalizeProviderRequiredClaims(req.RequiredClaims),
		SyncEmail:                     boolFromPtr(req.SyncEmail),
		SyncFullName:                  boolFromPtr(req.SyncFullName),
		SyncRole:                      syncRoleFromPtr(req.SyncRole),
		DepartmentClaimKey:            stringFromPtr(req.DepartmentClaimKey),
		ApplyEmailLinkingPolicy:       true,
		ApplyAllowedEmailDomainPolicy: true,
		ApplyRequiredClaimsPolicy:     true,
		ApplyProfileSyncPolicy:        hasProfileSyncPolicy(req),
		RoleClaimKey:                  req.RoleClaimKey,
		DefaultRoleID:                 defaultRoleIDFromPtr(req.DefaultRoleID),
		RoleMappings:                  normalizeProviderRoleMappings(req.RoleMappings),
		ApplyRoleMappingConfig:        true,
		Status:                        iamstatus.EntityStatus(req.Status),
	})
	if err != nil {
		return identityprovider.IdentityProvider{}, middleware.MapError(err)
	}
	return item, nil
}

func normalizeProviderRoleMappings(items []providerRoleMappingDTO) []identityprovider.RoleClaimMapping {
	if len(items) == 0 {
		return nil
	}
	out := make([]identityprovider.RoleClaimMapping, 0, len(items))
	for _, item := range items {
		item.ClaimValue = strings.TrimSpace(item.ClaimValue)
		if item.ClaimValue == "" || item.RoleID == 0 {
			continue
		}
		out = append(out, identityprovider.RoleClaimMapping{
			ClaimValue: item.ClaimValue,
			RoleID:     item.RoleID,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeProviderRequiredClaims(items []providerRequiredClaimDTO) []identityprovider.RequiredClaim {
	if len(items) == 0 {
		return nil
	}
	out := make([]identityprovider.RequiredClaim, 0, len(items))
	for _, item := range items {
		item.ClaimKey = strings.TrimSpace(item.ClaimKey)
		item.AllowedValues = normalizeRequiredClaimValues(item.AllowedValues)
		if item.ClaimKey == "" || len(item.AllowedValues) == 0 {
			continue
		}
		out = append(out, identityprovider.RequiredClaim{
			ClaimKey:      item.ClaimKey,
			AllowedValues: item.AllowedValues,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func defaultRoleIDFromPtr(value *uint64) uint64 {
	if value == nil {
		return 0
	}
	return *value
}

func allowEmailLinkingFromPtr(value *bool) bool {
	if value == nil {
		return true
	}
	return *value
}

func boolFromPtr(value *bool) bool {
	if value == nil {
		return false
	}
	return *value
}

func syncRoleFromPtr(value *bool) bool {
	if value == nil {
		return true
	}
	return *value
}

func stringFromPtr(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func hasProfileSyncPolicy(req upsertProviderRequestDTO) bool {
	return req.SyncEmail != nil || req.SyncFullName != nil || req.SyncRole != nil || req.DepartmentClaimKey != nil
}

func normalizeAllowedEmailDomains(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item = strings.ToLower(strings.TrimSpace(item))
		item = strings.TrimPrefix(item, "@")
		if item == "" {
			continue
		}
		if _, exists := seen[item]; exists {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeRequiredClaims(items []providerRequiredClaimDTO) []providerRequiredClaimDTO {
	if len(items) == 0 {
		return nil
	}
	out := make([]providerRequiredClaimDTO, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item.ClaimKey = strings.TrimSpace(item.ClaimKey)
		item.AllowedValues = normalizeRequiredClaimValues(item.AllowedValues)
		if item.ClaimKey == "" || len(item.AllowedValues) == 0 {
			continue
		}
		key := strings.ToLower(item.ClaimKey) + "|" + strings.ToLower(strings.Join(item.AllowedValues, "|"))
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

func normalizeRequiredClaimValues(items []string) []string {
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

func (h Handler) listProviders(r *http.Request) ([]identityprovider.IdentityProvider, *middleware.HTTPError) {
	items, err := h.ctx.Deps.IamUC.ListIdentityProviders(r.Context(), middleware.RequestContext(r))
	if err != nil {
		if err != interfaces.ErrUnavailable {
			return nil, middleware.MapError(err)
		}
		items = nil
	}

	seen := make(map[string]struct{}, len(items))
	out := make([]identityprovider.IdentityProvider, 0, len(items)+1)
	for _, item := range items {
		item.Normalize()
		seen[normalizedProviderKey(item.ProviderKey)] = struct{}{}
		out = append(out, item)
	}

	if bootstrap, ok := h.bootstrapProvider(); ok {
		if _, exists := seen[normalizedProviderKey(bootstrap.ProviderKey)]; !exists {
			out = append(out, bootstrap)
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		leftName := strings.ToLower(strings.TrimSpace(out[i].Name))
		rightName := strings.ToLower(strings.TrimSpace(out[j].Name))
		if leftName == rightName {
			return strings.ToLower(out[i].ProviderKey) < strings.ToLower(out[j].ProviderKey)
		}
		return leftName < rightName
	})

	return out, nil
}

func (h Handler) bootstrapProvider() (identityprovider.IdentityProvider, bool) {
	config := h.ctx.Deps.SSOBootstrapConfig
	if config == nil {
		return identityprovider.IdentityProvider{}, false
	}
	provider := identityprovider.IdentityProvider{
		ProviderKey:         config.ID,
		Name:                config.Name,
		Type:                defaultProviderType(config.Type),
		IssuerURL:           config.IssuerURL,
		ClientID:            config.ClientID,
		ClientSecret:        config.ClientSecret,
		RedirectURL:         config.RedirectURL,
		Scopes:              normalizeScopes(config.Scopes),
		AllowEmailLinking:   true,
		AllowedEmailDomains: nil,
		RequiredClaims:      nil,
		Status:              iamstatus.EntityStatusActive,
	}
	provider.Normalize()
	if provider.ProviderKey == "" {
		return identityprovider.IdentityProvider{}, false
	}
	if h.ctx.Deps.SSOProvider != nil && !h.ctx.Deps.SSOProvider.Enabled() {
		return identityprovider.IdentityProvider{}, false
	}
	return provider, true
}

func isRuntimeEnabled(item identityprovider.IdentityProvider) bool {
	return item.Status == iamstatus.EntityStatusActive &&
		defaultProviderType(item.Type) == "oidc" &&
		strings.TrimSpace(item.IssuerURL) != "" &&
		strings.TrimSpace(item.ClientID) != "" &&
		strings.TrimSpace(item.ClientSecret) != "" &&
		strings.TrimSpace(item.RedirectURL) != ""
}

func defaultProviderType(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "oidc"
	}
	return value
}

func normalizedProviderKey(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func normalizeScopes(scopes []string) []string {
	if len(scopes) == 0 {
		return nil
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
		return nil
	}
	return out
}
