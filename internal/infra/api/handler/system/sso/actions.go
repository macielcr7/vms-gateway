package sso

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	status "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	"github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func callbackMatchesAdmin(r *http.Request, publicOrigin, redirect string) bool {
	callback, err := url.Parse(redirect)
	if err != nil || callback.Host == "" {
		return false
	}
	if publicOrigin = strings.TrimSpace(publicOrigin); publicOrigin != "" {
		return strings.EqualFold(strings.TrimSuffix(publicOrigin, "/"), callback.Scheme+"://"+callback.Host)
	}
	// The Admin UI proxies /v1 without rewriting Host. Do not trust arbitrary forwarded headers.
	return strings.EqualFold(callback.Host, r.Host)
}

func (h Handler) requirePermission(r *http.Request, permission string) *middleware.HTTPError {
	if h.ctx.Deps.RBAC == nil {
		return middleware.MapError(interfaces.ErrUnavailable)
	}
	rc := middleware.RequestContext(r)
	ok, err := h.ctx.Deps.RBAC.HasPermission(r.Context(), rc, rc.RoleID, permission, time.Now().UTC())
	if err != nil {
		return middleware.MapError(err)
	}
	if !ok {
		return middleware.MapError(interfaces.ErrForbidden)
	}
	return nil
}

func (h Handler) requireGlobalProviderAdmin(r *http.Request) *middleware.HTTPError {
	rctx := middleware.RequestContext(r)
	if rctx.UserID == 0 || rctx.CondominiumID != 0 {
		return middleware.MapError(interfaces.ErrForbidden)
	}
	if httpErr := h.requirePermission(r, "access_control.write"); httpErr != nil {
		return httpErr
	}
	callerRole, err := h.ctx.Deps.IamUC.GetRole(r.Context(), rctx, rctx.RoleID)
	if err != nil {
		return middleware.MapError(err)
	}
	if callerRole.Status != status.EntityStatusActive || callerRole.DelegatedAssignable {
		return middleware.MapError(interfaces.ErrForbidden)
	}
	return nil
}

func (h Handler) serveBindingWrite(c *gin.Context, operation string, fn middleware.JSONHandler) {
	h.ctx.ServeAuthJSON(c, operation, "sso.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if e := h.requirePermission(r, "users.read"); e != nil {
			return 0, nil, e
		}
		return fn(r)
	})
}

// PostV1SystemSsoExternalIdentities adds a distinct subject without transferring an existing binding.
func (h Handler) PostV1SystemSsoExternalIdentities(c *gin.Context) {
	const operation = "system.sso.external_identities.create"
	policy := middleware.IdempotencyPolicy{AuthorizeReplay: func(r *http.Request, _ json.RawMessage) *middleware.HTTPError {
		var req openapi.SystemSsoExternalIdentityCreateRequest
		if e := shared.DecodeJSON(r.Body, &req); e != nil {
			return e
		}
		return middleware.MapError(h.ctx.Deps.IamUC.EnsureExternalIdentityTarget(r.Context(), middleware.RequestContext(r), uint64(req.UserId)))
	}}
	h.serveBindingWrite(c, operation, middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, operation, policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req openapi.SystemSsoExternalIdentityCreateRequest
		if e := shared.DecodeJSON(r.Body, &req); e != nil {
			return 0, nil, e
		}
		if req.UserId <= 0 {
			return 0, nil, middleware.MapError(interfaces.ErrInvalidArgument)
		}
		item, err := h.ctx.Deps.IamUC.CreateExternalIdentity(r.Context(), middleware.RequestContext(r), req.ProviderKey, req.ExternalSubject, uint64(req.UserId))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusCreated, openapi.SystemSsoExternalIdentityResponse{Data: toOpenAPIExternalIdentity(item)}, nil
	}))
}

// PostV1SystemSsoIdentityProvidersProviderKeyTest checks discovery on a stored configuration.
func (h Handler) PostV1SystemSsoIdentityProvidersProviderKeyTest(c *gin.Context, providerKey string) {
	h.ctx.ServeAuthJSON(c, "system.sso.providers.test", "sso.write", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := h.requireGlobalProviderAdmin(r); httpErr != nil {
			return 0, nil, httpErr
		}
		result, err := h.ctx.Deps.IamUC.TestSSOConnection(r.Context(), middleware.RequestContext(r), providerKey)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, openapi.SystemSsoConnectionTestResponse{Data: openapi.SystemSsoConnectionTest{
			Success: result.Success, TestedAt: result.TestedAt, Message: result.Message,
		}}, nil
	})
}
