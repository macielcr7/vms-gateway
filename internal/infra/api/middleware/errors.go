package middleware

import (
	"errors"
	"net/http"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/validation"
)

func WriteError(w http.ResponseWriter, status int, code, message string, details []any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = jsonEncode(w, ErrorResponse{Error: ErrorBody{Code: code, Message: message, Details: details}})
}

func MapError(err error) *HTTPError {
	if err == nil {
		return nil
	}

	switch {
	case errors.Is(err, validation.ErrValidation):
		return &HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "validation failed"}
	case errors.Is(err, interfaces.ErrInvalidArgument):
		return &HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "invalid argument"}
	case errors.Is(err, interfaces.ErrNotImplemented):
		return &HTTPError{Status: http.StatusNotImplemented, Code: "not_implemented", Message: "not implemented"}
	case errors.Is(err, interfaces.ErrNotFound):
		return &HTTPError{Status: http.StatusNotFound, Code: "not_found", Message: "not found"}
	case errors.Is(err, interfaces.ErrAlreadyExists):
		return &HTTPError{Status: http.StatusConflict, Code: "conflict", Message: "already exists"}
	case errors.Is(err, interfaces.ErrConflict):
		return &HTTPError{Status: http.StatusConflict, Code: "conflict", Message: "conflict"}
	case errors.Is(err, interfaces.ErrDvrCondominiumInUse):
		return &HTTPError{Status: http.StatusConflict, Code: "dvr_condominium_in_use", Message: "DVR condominium change blocked"}
	case errors.Is(err, interfaces.ErrUnauthorized):
		return &HTTPError{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "unauthorized"}
	case errors.Is(err, interfaces.ErrForbidden):
		return &HTTPError{Status: http.StatusForbidden, Code: "forbidden", Message: "forbidden"}
	case errors.Is(err, interfaces.ErrUnavailable):
		return &HTTPError{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "unavailable"}
	default:
		return &HTTPError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal error"}
	}
}
