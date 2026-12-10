package router

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/config"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	"github.com/macielcr7/vms-gateway/internal/infra/api/requestbody"
)

func limitControlBodies(cfg config.Config) gin.HandlerFunc {
	maxBodyBytes := cfg.HTTPMaxBodyBytes
	if maxBodyBytes <= 0 {
		maxBodyBytes = config.DefaultHTTPMaxBodyBytes
	}
	maxImportBytes := cfg.HTTPMaxImportBytes
	if maxImportBytes <= 0 {
		maxImportBytes = config.DefaultHTTPMaxImportBytes
	}
	timeout := cfg.HTTPBodyReadTimeout
	if timeout <= 0 {
		timeout = config.DefaultHTTPBodyReadTimeout
	}

	return func(c *gin.Context) {
		r := c.Request
		if !hasControlBody(r) {
			c.Next()
			return
		}
		limit := int64(maxBodyBytes)
		if r.Method == http.MethodPost {
			switch r.URL.Path {
			case "/v1/database/cameras/import-jobs", "/v1/database/dvrs/import-jobs", "/v1/vms/dvrs/import-jobs":
				limit = int64(maxImportBytes)
			}
		}

		controller := http.NewResponseController(c.Writer)
		// net/http may drain an unread HTTP/1 body after a rejection.
		deadlineSet := controller.SetReadDeadline(time.Now().Add(timeout)) == nil
		if r.ContentLength > limit {
			rejectControlBody(c, http.StatusRequestEntityTooLarge, "payload_too_large", "request body exceeds the allowed size")
			return
		}

		bounded := http.MaxBytesReader(c.Writer, r.Body, limit)
		// Read through EOF before validation so chunked requests cannot reach
		// schema decoding, authentication or idempotency with an oversized body.
		data, err := io.ReadAll(bounded)
		if err != nil {
			var tooLarge *http.MaxBytesError
			var timeoutErr net.Error
			switch {
			case errors.As(err, &tooLarge):
				rejectControlBody(c, http.StatusRequestEntityTooLarge, "payload_too_large", "request body exceeds the allowed size")
			case errors.As(err, &timeoutErr) && timeoutErr.Timeout():
				rejectControlBody(c, http.StatusRequestTimeout, "request_timeout", "request body read timed out")
			default:
				rejectControlBody(c, http.StatusBadRequest, "bad_request", "could not read request body")
			}
			return
		}
		_ = bounded.Close()
		if deadlineSet {
			_ = controller.SetReadDeadline(time.Time{})
		}
		// Replace GetBody too: an existing factory must not restore bytes that
		// were never checked against the control-body limit.
		setLength := r.GetBody == nil
		r.GetBody = func() (io.ReadCloser, error) { return requestbody.NewBounded(data, setLength), nil }
		r.Body, _ = r.GetBody()
		c.Next()
	}
}

func hasControlBody(r *http.Request) bool {
	if r.Body == nil || r.Body == http.NoBody {
		return false
	}
	switch r.URL.Path {
	case "/healthz", "/readyz", "/metrics":
		return true
	}
	return requiresOpenAPIValidation(r.URL.Path) || strings.HasPrefix(r.URL.Path, "/internal/v1/")
}

func rejectControlBody(c *gin.Context, status int, code string, message string) {
	// Leave the remainder unread and let net/http close the HTTP/1 connection.
	if c.Request.ProtoMajor == 1 {
		c.Header("Connection", "close")
	}
	middleware.WriteError(c.Writer, status, code, message, nil)
	c.Abort()
}
