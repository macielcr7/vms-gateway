package validation

import (
	"errors"
	"testing"
)

func TestValidationError_Unwrap(t *testing.T) {
	err := ValidationError{Fields: []FieldError{{Field: "name", Message: "required"}}}
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected errors.Is(err, ErrValidation)=true")
	}
}
