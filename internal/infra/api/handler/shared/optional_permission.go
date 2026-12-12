package shared

import (
	"net/http"
	"time"

	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

// HasOptionalPermission keeps an optional enrichment from denying the main response.
func (c *Context) HasOptionalPermission(r *http.Request, permission string) bool {
	if c.Deps.RBAC == nil {
		return false
	}
	allowed, err := c.Deps.RBAC.HasPermission(r.Context(), middleware.RequestContext(r), middleware.RoleID(r), permission, time.Now().UTC())
	return err == nil && allowed
}
