package validation

import (
	"errors"
	"fmt"
	"strings"
)

var ErrValidation = errors.New("validation error")

type FieldError struct {
	Field   string
	Message string
}

type ValidationError struct {
	Fields []FieldError
}

func (e ValidationError) Error() string {
	if len(e.Fields) == 0 {
		return ErrValidation.Error()
	}
	parts := make([]string, 0, len(e.Fields))
	for _, fe := range e.Fields {
		if fe.Field == "" {
			parts = append(parts, fe.Message)
			continue
		}
		parts = append(parts, fmt.Sprintf("%s: %s", fe.Field, fe.Message))
	}
	return "validation error: " + strings.Join(parts, ", ")
}

func (e ValidationError) Unwrap() error { return ErrValidation }
