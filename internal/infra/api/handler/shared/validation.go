package shared

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/asaskevich/govalidator"

	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	"github.com/macielcr7/vms-gateway/internal/infra/api/requestbody"
)

type ValidationDetail struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type normalizer interface {
	Normalize()
}

var registerValidatorsOnce sync.Once

func registerGovalidatorTags() {
	govalidator.TagMap["positive"] = govalidator.Validator(func(str string) bool {
		s := strings.TrimSpace(str)
		if s == "" {
			return false
		}

		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return i > 0
		}
		if u, err := strconv.ParseUint(s, 10, 64); err == nil {
			return u > 0
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f > 0
		}
		return false
	})
}

func InvalidJSONError() *middleware.HTTPError {
	return &middleware.HTTPError{
		Status:  http.StatusBadRequest,
		Code:    "bad_request",
		Message: "invalid json",
	}
}

func ValidationFailed(details []ValidationDetail) *middleware.HTTPError {
	if len(details) == 0 {
		details = []ValidationDetail{{Message: "invalid request"}}
	}

	sort.Slice(details, func(i, j int) bool {
		if details[i].Field == details[j].Field {
			return details[i].Message < details[j].Message
		}
		return details[i].Field < details[j].Field
	})

	out := make([]any, 0, len(details))
	for _, d := range details {
		out = append(out, d)
	}

	return &middleware.HTTPError{
		Status:  http.StatusBadRequest,
		Code:    "bad_request",
		Message: "validation failed",
		Details: out,
	}
}

func DecodeJSON(body io.Reader, out any) *middleware.HTTPError {
	if requestbody.DecodeValidated(body, out) {
		return nil
	}
	if err := json.NewDecoder(body).Decode(out); err != nil {
		return InvalidJSONError()
	}
	return nil
}

func ValidateStruct(v any) *middleware.HTTPError {
	registerValidatorsOnce.Do(registerGovalidatorTags)

	if n, ok := v.(normalizer); ok {
		n.Normalize()
	}

	ok, err := govalidator.ValidateStruct(v)
	if err == nil && ok {
		return nil
	}
	if err == nil && !ok {
		return ValidationFailed([]ValidationDetail{{Message: "invalid request"}})
	}
	return ValidationFailed(detailsFromGovalidatorError(err))
}

func PrefixValidationError(prefix string, httpErr *middleware.HTTPError) *middleware.HTTPError {
	if httpErr == nil {
		return nil
	}

	if prefix == "" {
		return httpErr
	}

	details := make([]ValidationDetail, 0, len(httpErr.Details))
	for _, it := range httpErr.Details {
		d, ok := it.(ValidationDetail)
		if !ok {
			details = append(details, ValidationDetail{Field: prefix, Message: httpErr.Message})
			continue
		}
		field := d.Field
		if field == "" {
			field = prefix
		} else {
			field = prefix + "." + field
		}
		details = append(details, ValidationDetail{Field: field, Message: d.Message})
	}

	return ValidationFailed(details)
}

func detailsFromGovalidatorError(err error) []ValidationDetail {
	if err == nil {
		return nil
	}

	switch e := err.(type) {
	case govalidator.Error:
		return []ValidationDetail{{Field: e.Name, Message: messageFromGovalidatorError(e)}}
	case govalidator.Errors:
		out := make([]ValidationDetail, 0, len(e.Errors()))
		for _, sub := range e.Errors() {
			out = append(out, detailsFromGovalidatorError(sub)...)
		}
		return out
	default:
		return []ValidationDetail{{Message: err.Error()}}
	}
}

func messageFromGovalidatorError(e govalidator.Error) string {
	if e.CustomErrorMessageExists {
		return e.Err.Error()
	}

	switch e.Validator {
	case "required":
		return "is required"
	case "positive":
		return "must be greater than 0"
	case "email":
		return "must be a valid email"
	case "ip":
		return "must be a valid IP address"
	case "in":
		if allowed := parseInAllowedValues(e.Err.Error()); allowed != "" {
			return "must be one of: " + allowed
		}
		return e.Err.Error()
	case "range":
		min, max, ok := parseValidatorBounds("range", e.Err.Error())
		if ok {
			return fmt.Sprintf("must be between %s and %s", min, max)
		}
		return e.Err.Error()
	case "stringlength":
		min, max, ok := parseValidatorBounds("stringlength", e.Err.Error())
		if ok {
			if min == "0" {
				return fmt.Sprintf("must be at most %s characters", max)
			}
			return fmt.Sprintf("length must be between %s and %s characters", min, max)
		}
		return e.Err.Error()
	default:
		return e.Err.Error()
	}
}

func parseInAllowedValues(msg string) string {
	// Example: "foo does not validate as in(a|b|c)"
	i := strings.Index(msg, "in(")
	if i < 0 {
		return ""
	}
	rest := msg[i+3:]
	j := strings.Index(rest, ")")
	if j < 0 {
		return ""
	}
	return strings.ReplaceAll(rest[:j], "|", ", ")
}

func parseValidatorBounds(validator, msg string) (string, string, bool) {
	i := strings.Index(msg, validator+"(")
	if i < 0 {
		return "", "", false
	}
	rest := msg[i+len(validator)+1:]
	j := strings.Index(rest, ")")
	if j < 0 {
		return "", "", false
	}

	inner := rest[:j]
	parts := strings.Split(inner, "|")
	if len(parts) != 2 {
		return "", "", false
	}
	return parts[0], parts[1], true
}
