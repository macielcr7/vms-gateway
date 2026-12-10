package shared

import (
	"errors"
	"strings"
	"testing"

	"github.com/asaskevich/govalidator"

	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

func TestDecodeJSON_Invalid(t *testing.T) {
	var out struct{}
	httpErr := DecodeJSON(strings.NewReader("{"), &out)
	if httpErr == nil {
		t.Fatalf("expected error")
	}
	if httpErr.Status != 400 || httpErr.Code == "" {
		t.Fatalf("unexpected http error: %+v", httpErr)
	}
}

type validatingSample struct {
	Name string `valid:"required"`
}

func (s *validatingSample) Normalize() {
	s.Name = strings.TrimSpace(s.Name)
}

func TestValidateStruct_Normalizes(t *testing.T) {
	s := &validatingSample{Name: "  x  "}
	if httpErr := ValidateStruct(s); httpErr != nil {
		t.Fatalf("unexpected error: %+v", httpErr)
	}
	if s.Name != "x" {
		t.Fatalf("expected normalized name, got %q", s.Name)
	}
}

func TestValidateStruct_Required(t *testing.T) {
	s := &validatingSample{Name: ""}
	httpErr := ValidateStruct(s)
	if httpErr == nil {
		t.Fatalf("expected error")
	}
	if httpErr.Status != 400 || httpErr.Code != "bad_request" {
		t.Fatalf("unexpected http error: %+v", httpErr)
	}
	if len(httpErr.Details) == 0 {
		t.Fatalf("expected details")
	}
	d, ok := httpErr.Details[0].(ValidationDetail)
	if !ok {
		t.Fatalf("expected ValidationDetail, got %T", httpErr.Details[0])
	}
	if d.Field != "Name" {
		t.Fatalf("field=%q", d.Field)
	}
	if d.Message == "" {
		t.Fatalf("expected message")
	}
}

func TestValidationFailed_Sorts(t *testing.T) {
	httpErr := ValidationFailed([]ValidationDetail{
		{Field: "b", Message: "2"},
		{Field: "a", Message: "2"},
		{Field: "a", Message: "1"},
	})
	if httpErr == nil {
		t.Fatalf("expected error")
	}
	if len(httpErr.Details) != 3 {
		t.Fatalf("details=%v", httpErr.Details)
	}

	a1 := httpErr.Details[0].(ValidationDetail)
	a2 := httpErr.Details[1].(ValidationDetail)
	b := httpErr.Details[2].(ValidationDetail)
	if a1.Field != "a" || a1.Message != "1" {
		t.Fatalf("unexpected detail: %+v", a1)
	}
	if a2.Field != "a" || a2.Message != "2" {
		t.Fatalf("unexpected detail: %+v", a2)
	}
	if b.Field != "b" {
		t.Fatalf("unexpected detail: %+v", b)
	}
}

func TestPrefixValidationError(t *testing.T) {
	base := ValidationFailed([]ValidationDetail{{Field: "name", Message: "is required"}})
	out := PrefixValidationError("items[0]", base)
	if out == nil {
		t.Fatalf("expected error")
	}
	d := out.Details[0].(ValidationDetail)
	if d.Field != "items[0].name" {
		t.Fatalf("field=%q", d.Field)
	}
}

func TestParseInAllowedValues(t *testing.T) {
	got := parseInAllowedValues("foo does not validate as in(a|b|c)")
	if got != "a, b, c" {
		t.Fatalf("got=%q", got)
	}
}

func TestParseValidatorBounds(t *testing.T) {
	min, max, ok := parseValidatorBounds("range", "foo does not validate as range(1|10)")
	if !ok || min != "1" || max != "10" {
		t.Fatalf("min=%q max=%q ok=%v", min, max, ok)
	}
}

func TestMessageFromGovalidatorError(t *testing.T) {
	{
		msg := messageFromGovalidatorError(govalidator.Error{
			Name:      "Order",
			Validator: "in",
			Err:       errors.New("Order does not validate as in(asc|desc)"),
		})
		if msg != "must be one of: asc, desc" {
			t.Fatalf("msg=%q", msg)
		}
	}

	{
		msg := messageFromGovalidatorError(govalidator.Error{
			Name:      "Seconds",
			Validator: "range",
			Err:       errors.New("Seconds does not validate as range(1|3)"),
		})
		if msg != "must be between 1 and 3" {
			t.Fatalf("msg=%q", msg)
		}
	}

	{
		msg := messageFromGovalidatorError(govalidator.Error{
			Name:      "Name",
			Validator: "stringlength",
			Err:       errors.New("Name does not validate as stringlength(0|10)"),
		})
		if msg != "must be at most 10 characters" {
			t.Fatalf("msg=%q", msg)
		}
	}
}

func TestInvalidJSONError(t *testing.T) {
	httpErr := InvalidJSONError()
	if httpErr == nil || httpErr.Status != 400 || httpErr.Code == "" {
		t.Fatalf("unexpected http error: %+v", httpErr)
	}
}

func TestValidationFailed_DefaultsWhenNoDetails(t *testing.T) {
	httpErr := ValidationFailed(nil)
	if httpErr == nil || len(httpErr.Details) != 1 {
		t.Fatalf("unexpected http error: %+v", httpErr)
	}
	if _, ok := httpErr.Details[0].(ValidationDetail); !ok {
		t.Fatalf("expected ValidationDetail, got %T", httpErr.Details[0])
	}
}

func TestDetailsFromGovalidatorError_DefaultCase(t *testing.T) {
	err := errors.New("boom")
	details := detailsFromGovalidatorError(err)
	if len(details) != 1 || details[0].Message != "boom" {
		t.Fatalf("unexpected details: %+v", details)
	}
}

func TestPrefixValidationError_NoPrefix(t *testing.T) {
	base := &middleware.HTTPError{Message: "x"}
	if got := PrefixValidationError("", base); got != base {
		t.Fatalf("expected same error")
	}
}
