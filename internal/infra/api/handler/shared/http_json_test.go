package shared

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

func TestJSONHandler_Success_EncodesBody(t *testing.T) {
	h := jsonHandler(func(r *http.Request) (int, any, *middleware.HTTPError) {
		_ = r
		return http.StatusCreated, map[string]any{"ok": true}, nil
	})

	req := httptest.NewRequest(http.MethodPost, "http://example/", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("status=%d", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("content-type=%q", ct)
	}

	var got map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if got["ok"] != true {
		t.Fatalf("expected ok=true, got %v", got["ok"])
	}
}

func TestJSONHandler_Success_NilBody(t *testing.T) {
	h := jsonHandler(func(r *http.Request) (int, any, *middleware.HTTPError) {
		_ = r
		return http.StatusNoContent, nil, nil
	})

	req := httptest.NewRequest(http.MethodGet, "http://example/", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("status=%d", rr.Code)
	}
	if rr.Body.Len() != 0 {
		t.Fatalf("expected empty body")
	}
}

func TestJSONHandler_Error_WritesMiddlewareError(t *testing.T) {
	h := jsonHandler(func(r *http.Request) (int, any, *middleware.HTTPError) {
		_ = r
		return 0, nil, &middleware.HTTPError{
			Status:  http.StatusBadRequest,
			Code:    "bad_request",
			Message: "validation failed",
		}
	})

	req := httptest.NewRequest(http.MethodGet, "http://example/", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rr.Code)
	}

	var got middleware.ErrorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if got.Error.Code != "bad_request" {
		t.Fatalf("code=%q", got.Error.Code)
	}
	if got.Error.Message == "" {
		t.Fatalf("expected message")
	}
}
