package router

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/config"
)

const (
	corsAllowMethods  = "GET,POST,PATCH,DELETE,OPTIONS"
	corsAllowHeaders  = "Authorization,Content-Type,Idempotency-Key,X-Correlation-Id,X-Request-Id"
	corsExposeHeaders = "X-Correlation-Id,X-Request-Id"
)

func browserCORSMiddleware(cfg config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := strings.TrimSpace(c.Request.Header.Get("Origin"))
		if origin == "" {
			c.Next()
			return
		}

		allowedOrigin, ok := resolveAllowedOrigin(cfg.CORSAllowedOrigins, origin)
		if !ok {
			c.Next()
			return
		}

		headers := c.Writer.Header()
		headers.Add("Vary", "Origin")
		headers.Set("Access-Control-Allow-Origin", allowedOrigin)
		headers.Set("Access-Control-Allow-Methods", corsAllowMethods)
		headers.Set("Access-Control-Allow-Headers", corsAllowHeaders)
		headers.Set("Access-Control-Expose-Headers", corsExposeHeaders)
		headers.Set("Access-Control-Max-Age", "600")

		if c.Request.Method == http.MethodOptions {
			c.Status(http.StatusNoContent)
			c.Abort()
			return
		}

		c.Next()
	}
}

func resolveAllowedOrigin(allowedOrigins []string, origin string) (string, bool) {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return "", false
	}
	for _, allowed := range allowedOrigins {
		normalized := strings.TrimSpace(allowed)
		if normalized == "" {
			continue
		}
		if normalized == "*" {
			return "*", true
		}
		if strings.EqualFold(normalized, origin) {
			return origin, true
		}
	}
	return "", false
}
