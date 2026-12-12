package shared

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

func (ctx *Context) ServePublic(c *gin.Context, hfn middleware.JSONHandler) {
	hh := ctx.Mw.WrapPublic(jsonHandler(hfn))
	hh.ServeHTTP(c.Writer, c.Request)
}

func (ctx *Context) ServePublicNoRateLimitJSON(c *gin.Context, routeName string, hfn middleware.JSONHandler) {
	hh := ctx.Mw.WrapPublicNoRateLimit(routeName, jsonHandler(hfn))
	hh.ServeHTTP(c.Writer, c.Request)
}

func (ctx *Context) ServeAuthJSON(c *gin.Context, routeName, permission string, hfn middleware.JSONHandler) {
	ctx.serveAuthJSON(c, routeName, permission, hfn, nil)
}

// ServeAuthJSONWithFallback supports an alternate authentication flow for unauthorized requests.
func (ctx *Context) ServeAuthJSONWithFallback(c *gin.Context, routeName, permission string, hfn, unauthorizedFallback middleware.JSONHandler) {
	ctx.serveAuthJSON(c, routeName, permission, hfn, jsonHandler(unauthorizedFallback))
}

func (ctx *Context) serveAuthJSON(c *gin.Context, routeName, permission string, hfn middleware.JSONHandler, unauthorizedFallback http.Handler) {
	hh := ctx.Mw.WrapAuthWithFallback(routeName, permission, jsonHandler(hfn), unauthorizedFallback)
	r := c.Request
	if strings.TrimSpace(r.Header.Get("Idempotency-Key")) != "" {
		targets := make(map[string]string, len(c.Params))
		for _, param := range c.Params {
			// Match the value bound by the generated OpenAPI wrapper for simple path parameters.
			value, err := url.QueryUnescape(param.Value)
			if err != nil {
				value = param.Value
			}
			if param.Key == "id" || strings.HasSuffix(param.Key, "_id") {
				if id, err := strconv.ParseInt(value, 10, 64); err == nil {
					value = strconv.FormatInt(id, 10)
				}
			}
			targets[param.Key] = strings.TrimSpace(value)
		}
		r = middleware.WithIdempotencyRoute(r, c.FullPath(), targets)
	}
	hh.ServeHTTP(c.Writer, r)
}

func (ctx *Context) ServeInternalJSON(c *gin.Context, routeName string, hfn middleware.JSONHandler) {
	hh := ctx.Mw.WrapInternal(routeName, jsonHandler(hfn))
	hh.ServeHTTP(c.Writer, c.Request)
}

func jsonHandler(h middleware.JSONHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status, resp, httpErr := h(r)
		if httpErr != nil {
			for key, value := range httpErr.Headers {
				w.Header().Set(key, value)
			}
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if resp == nil {
			return
		}
		_ = json.NewEncoder(w).Encode(resp)
	})
}
