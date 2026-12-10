package validation

import (
	"errors"
	"testing"
)

type sample struct {
	Name string `valid:"required"`
}

func TestGovalidator_ValidateStruct_Ok(t *testing.T) {
	v := Govalidator{}
	if err := v.ValidateStruct(sample{Name: "x"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGovalidator_ValidateStruct_Fails(t *testing.T) {
	v := Govalidator{}
	err := v.ValidateStruct(sample{Name: ""})
	if err == nil {
		t.Fatalf("expected error")
	}
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation, got %v", err)
	}
}
