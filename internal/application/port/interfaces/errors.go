package interfaces

import "errors"

var (
	ErrDvrCondominiumInUse = errors.New("dvr condominium in use")
	ErrNotFound            = errors.New("not_found")
	ErrAlreadyExists       = errors.New("already_exists")
	ErrConflict            = errors.New("conflict")
	ErrInvalidArgument     = errors.New("invalid_argument")
	ErrNotImplemented      = errors.New("not_implemented")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrForbidden           = errors.New("forbidden")
	ErrUnavailable         = errors.New("unavailable")
)
