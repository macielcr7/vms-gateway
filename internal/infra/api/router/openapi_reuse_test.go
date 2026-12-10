package router

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	legacyrouter "github.com/getkin/kin-openapi/routers/legacy"
	"github.com/gin-gonic/gin"
	"github.com/macielcr7/vms-gateway/internal/config"
	apishared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
	"github.com/macielcr7/vms-gateway/internal/infra/api/requestbody"
)

// legacyValidation follows the former full kin-openapi validation path.
func legacyValidation(t testing.TB) gin.HandlerFunc {
	t.Helper()
	swagger, err := openapi.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	spec := *swagger
	spec.Servers = nil
	router, err := legacyrouter.NewRouter(&spec)
	if err != nil {
		t.Fatal(err)
	}
	return func(c *gin.Context) {
		if !requiresOpenAPIValidation(c.Request.URL.Path) {
			c.Next()
			return
		}
		route, params, err := router.FindRoute(c.Request)
		if err == nil {
			input := &openapi3filter.RequestValidationInput{Request: c.Request, PathParams: params, Route: route,
				Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
			err = openapi3filter.ValidateRequest(c.Request.Context(), input)
		}
		if err != nil {
			writeOpenAPIValidationError(c.Writer, err)
			c.Abort()
			return
		}
		c.Next()
	}
}

func TestReusableOpenAPIValidationMatchesLegacy(t *testing.T) {
	optimized, err := newOpenAPIRequestValidator()
	if err != nil {
		t.Fatal(err)
	}
	build := func(validator gin.HandlerFunc) *gin.Engine {
		r := gin.New()
		r.Use(limitControlBodies(config.Config{}), validator)
		r.POST("/v1/vms/dvr/:dvr_id/recordings/start", func(c *gin.Context) {
			var dto benchmarkRecordingsRequest
			if err := apishared.DecodeJSON(c.Request.Body, &dto); err != nil {
				c.Status(http.StatusBadRequest)
				return
			}
			remaining, _ := io.ReadAll(c.Request.Body)
			_ = json.NewEncoder(c.Writer).Encode(struct {
				DTO       benchmarkRecordingsRequest `json:"dto"`
				Remaining string                     `json:"remaining"`
			}{dto, string(remaining)})
		})
		return r
	}
	before, after := build(legacyValidation(t)), build(optimized)
	tests := []struct{ name, path, contentType, body string }{
		{"valid", "/v1/vms/dvr/1/recordings/start", "application/json", `{"recordings":[{"camera_id":9007199254740993,"seconds":60}]}`},
		{"charset", "/v1/vms/dvr/1/recordings/start", "application/json; charset=utf-8", `{"recordings":[{"camera_id":1,"seconds":60}]}`},
		{"case collision", "/v1/vms/dvr/1/recordings/start", "application/json", `{"recordings":[{"camera_id":1,"CAMERA_ID":2,"seconds":60}]}`},
		{"duplicate with bad earlier value", "/v1/vms/dvr/1/recordings/start", "application/json", `{"recordings":[{"camera_id":"bad","camera_id":2,"seconds":60}]}`},
		{"unknown field", "/v1/vms/dvr/1/recordings/start", "application/json", `{"recordings":[{"camera_id":1,"seconds":60,"extra":true}]}`},
		{"null", "/v1/vms/dvr/1/recordings/start", "application/json", `{"recordings":[{"camera_id":null,"seconds":60}]}`},
		{"bad schema", "/v1/vms/dvr/1/recordings/start", "application/json", `{"recordings":[{"camera_id":0,"seconds":60}]}`},
		{"bad JSON", "/v1/vms/dvr/1/recordings/start", "application/json", `{`},
		{"trailing token", "/v1/vms/dvr/1/recordings/start", "application/json", `{"recordings":[{"camera_id":1,"seconds":60}]} {}`},
		{"trailing invalid", "/v1/vms/dvr/1/recordings/start", "application/json", `{"recordings":[{"camera_id":1,"seconds":60}]} !`},
		{"large whitespace", "/v1/vms/dvr/1/recordings/start", "application/json", `{"recordings":[{"camera_id":1,"seconds":60}]}` + strings.Repeat(" ", 8000)},
		{"unsupported media", "/v1/vms/dvr/1/recordings/start", "text/plain", `{"recordings":[{"camera_id":1,"seconds":60}]}`},
		{"missing media", "/v1/vms/dvr/1/recordings/start", "", `{"recordings":[{"camera_id":1,"seconds":60}]}`},
		{"bad path parameter", "/v1/vms/dvr/not-an-id/recordings/start", "application/json", `{"recordings":[{"camera_id":1,"seconds":60}]}`},
		{"undocumented path", "/v1/vms/dvr/1/not-a-route", "application/json", `{}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := func(engine *gin.Engine) (int, string) {
				req := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(tt.body))
				if tt.contentType != "" {
					req.Header.Set("Content-Type", tt.contentType)
				}
				rec := httptest.NewRecorder()
				engine.ServeHTTP(rec, req)
				return rec.Code, rec.Body.String()
			}
			wantCode, wantBody := run(before)
			gotCode, gotBody := run(after)
			if gotCode != wantCode || gotBody != wantBody {
				t.Fatalf("got %d %q, want %d %q", gotCode, gotBody, wantCode, wantBody)
			}
		})
	}
}

func TestReusableOpenAPIValidationFallsBackForDefaults(t *testing.T) {
	field := openapi3.NewStringSchema()
	field.Default = "default-value"
	body := openapi3.NewRequestBody().WithJSONSchema(openapi3.NewObjectSchema().WithProperty("field", field))
	req := httptest.NewRequest(http.MethodPost, "/v1/example", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Body = requestbody.New([]byte(`{}`))
	input := &openapi3filter.RequestValidationInput{Request: req, Options: &openapi3filter.Options{}}
	if validateReusableJSONBody(input, body) {
		t.Fatal("default insertion must use original body validator")
	}
	if err := openapi3filter.ValidateRequestBody(req.Context(), input, body); err != nil {
		t.Fatal(err)
	}
	updated, err := io.ReadAll(req.Body)
	if err != nil || string(updated) != `{"field":"default-value"}` {
		t.Fatalf("rewritten body=%q error=%v", updated, err)
	}
}

func TestControlBodyCannotRestoreDifferentGetBody(t *testing.T) {
	r := gin.New()
	r.Use(limitControlBodies(config.Config{HTTPMaxBodyBytes: 4}))
	r.POST("/v1/example", func(c *gin.Context) {
		body, err := c.Request.GetBody()
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = io.Copy(c.Writer, body)
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/example", strings.NewReader("safe"))
	req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("unbounded")), nil }
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "safe" {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
}
