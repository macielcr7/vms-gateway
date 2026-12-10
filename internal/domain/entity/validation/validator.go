package validation

import (
	"fmt"

	"github.com/asaskevich/govalidator"
)

type Validator interface {
	ValidateStruct(v any) error
}

type Govalidator struct{}

func (Govalidator) ValidateStruct(v any) error {
	ok, err := govalidator.ValidateStruct(v)
	if err == nil && ok {
		return nil
	}
	if err == nil && !ok {
		return ValidationError{}
	}
	return normalizeError(err)
}

func normalizeError(err error) error {
	if err == nil {
		return nil
	}
	switch e := err.(type) {
	case govalidator.Errors:
		fields := make([]FieldError, 0, len(e.Errors()))
		for _, sub := range e.Errors() {
			fields = append(fields, FieldError{Message: sub.Error()})
		}
		return ValidationError{Fields: fields}
	default:
		return ValidationError{Fields: []FieldError{{Message: fmt.Sprintf("%v", err)}}}
	}
}
