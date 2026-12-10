package router

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	legacyrouter "github.com/getkin/kin-openapi/routers/legacy"
	"github.com/gin-gonic/gin"

	apishared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
	"github.com/macielcr7/vms-gateway/internal/infra/api/requestbody"
)

func newOpenAPIRequestValidator() (gin.HandlerFunc, error) {
	swagger, err := openapi.GetSwagger()
	if err != nil {
		return nil, err
	}

	swaggerForValidation := *swagger
	swaggerForValidation.Servers = nil

	router, err := legacyrouter.NewRouter(&swaggerForValidation)
	if err != nil {
		return nil, err
	}

	return func(c *gin.Context) {
		if !requiresOpenAPIValidation(c.Request.URL.Path) {
			c.Next()
			return
		}

		route, pathParams, err := router.FindRoute(c.Request)
		if err != nil {
			writeOpenAPIValidationError(c.Writer, err)
			c.Abort()
			return
		}

		input := &openapi3filter.RequestValidationInput{
			Request:    c.Request,
			PathParams: pathParams,
			Route:      route,
			Options: &openapi3filter.Options{
				AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
			},
		}
		// Keep kin-openapi responsible for security and every parameter. Its
		// v0.133.0 JSON body decoder discards the decoded value, so validate a
		// bounded, explicitly declared JSON body separately when possible.
		input.Options.ExcludeRequestBody = true
		err = openapi3filter.ValidateRequest(c.Request.Context(), input)
		input.Options.ExcludeRequestBody = false
		if err == nil && route.Operation.RequestBody != nil {
			body := route.Operation.RequestBody.Value
			if buffer, ok := input.Request.Body.(*requestbody.Buffer); ok {
				if length, set := buffer.ValidationContentLength(); set {
					input.Request.ContentLength = length
				}
			}
			if !validateReusableJSONBody(input, body) {
				err = openapi3filter.ValidateRequestBody(c.Request.Context(), input, body)
			}
		}
		if err != nil {
			writeOpenAPIValidationError(c.Writer, err)
			c.Abort()
			return
		}

		c.Next()
	}, nil
}

// validateReusableJSONBody follows the successful JSON branch of
// openapi3filter.ValidateRequestBody in kin-openapi v0.133.0. All other cases,
// including decode/schema errors and inserted defaults, use that function so
// the original diagnostics and body-rewrite semantics are retained.
func validateReusableJSONBody(input *openapi3filter.RequestValidationInput, body *openapi3.RequestBody) bool {
	buffer, ok := input.Request.Body.(*requestbody.Buffer)
	if !ok || !buffer.Unread() || body == nil {
		return false
	}
	contentType := input.Request.Header.Get("Content-Type")
	mediaType, _, _ := strings.Cut(contentType, ";")
	media := body.Content.Get(contentType)
	if mediaType != "application/json" || media == nil || media != body.Content["application/json"] || media.Schema == nil || media.Schema.Value == nil {
		return false
	}
	reader := buffer.Reader()
	decoder := json.NewDecoder(reader)
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return false
	}
	decodedBytes := reader.Size() - int64(reader.Len())
	complete := buffer.CompleteJSON(decoder.InputOffset())
	defaultsSet := false
	if err := media.Schema.Value.VisitJSON(value, openapi3.VisitAsRequest(), openapi3.DefaultsSet(func() { defaultsSet = true })); err != nil || defaultsSet {
		return false
	}
	buffer.SetValidatedJSON(value, complete, decodedBytes)
	return true
}

func requiresOpenAPIValidation(path string) bool {
	return strings.HasPrefix(path, "/v1/")
}

func writeGeneratedOpenAPIError(w http.ResponseWriter, statusCode int, err error) {
	status := normalizeOpenAPIStatus(statusCode)
	code, message := errorCodeAndMessage(status)
	details := validationDetailsFromGeneratedError(err)
	middleware.WriteError(w, status, code, message, details)
}

func writeOpenAPIValidationError(w http.ResponseWriter, err error) {
	converted := openapi3filter.ConvertErrors(err)
	validationErr, ok := converted.(*openapi3filter.ValidationError)
	if !ok {
		details := []any{apishared.ValidationDetail{Message: err.Error()}}
		middleware.WriteError(w, http.StatusBadRequest, "bad_request", "validation failed", details)
		return
	}

	status := validationErr.Status
	if status == 0 {
		status = http.StatusBadRequest
	}
	status = normalizeOpenAPIStatus(status)
	code, message := errorCodeAndMessage(status)
	middleware.WriteError(w, status, code, message, validationDetailsFromValidationError(validationErr))
}

func normalizeOpenAPIStatus(status int) int {
	if status == http.StatusUnprocessableEntity {
		return http.StatusBadRequest
	}
	return status
}

func errorCodeAndMessage(status int) (string, string) {
	switch status {
	case http.StatusNotFound:
		return "not_found", "route not found"
	case http.StatusMethodNotAllowed:
		return "method_not_allowed", "method not allowed"
	case http.StatusUnsupportedMediaType:
		return "unsupported_media_type", "unsupported media type"
	default:
		return "bad_request", "validation failed"
	}
}

func validationDetailsFromGeneratedError(err error) []any {
	if err == nil {
		return nil
	}

	raw := err.Error()
	field := ""
	const prefix = "Invalid format for parameter "
	if strings.HasPrefix(raw, prefix) {
		rest := strings.TrimPrefix(raw, prefix)
		if i := strings.Index(rest, ":"); i >= 0 {
			field = rest[:i]
		}
	}

	details := []any{apishared.ValidationDetail{Field: field, Message: "invalid format"}}
	if field == "" {
		details = []any{apishared.ValidationDetail{Message: raw}}
	}
	return details
}

func validationDetailsFromValidationError(err *openapi3filter.ValidationError) []any {
	if err == nil {
		return nil
	}

	field := ""
	if err.Source != nil {
		switch {
		case err.Source.Parameter != "":
			field = strings.TrimSpace(err.Source.Parameter)
		case err.Source.Pointer != "":
			field = normalizeOpenAPIField(err.Source.Pointer)
		}
	}

	message := strings.TrimSpace(err.Detail)
	if message == "" {
		message = strings.TrimSpace(err.Title)
	}
	if message == "" {
		return nil
	}

	// Keep plain 404/405 route mismatches concise.
	if field == "" && err.Detail == "" && (err.Status == http.StatusNotFound || err.Status == http.StatusMethodNotAllowed) {
		return nil
	}

	return []any{apishared.ValidationDetail{Field: field, Message: message}}
}

func normalizeOpenAPIField(pointer string) string {
	pointer = strings.TrimSpace(pointer)
	pointer = strings.TrimPrefix(pointer, "/")
	if pointer == "" {
		return ""
	}
	return strings.ReplaceAll(pointer, "/", ".")
}
