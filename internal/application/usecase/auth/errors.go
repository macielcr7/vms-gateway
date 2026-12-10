package auth

import (
	"errors"
	"time"
)

var ErrLoginLocked = errors.New("login_locked")

type LoginLockedError struct {
	RetryAfter time.Duration
}

func NewLoginLockedError(retryAfter time.Duration) LoginLockedError {
	if retryAfter < time.Second {
		retryAfter = time.Second
	}
	return LoginLockedError{RetryAfter: retryAfter}
}

func (e LoginLockedError) Error() string {
	return "login temporarily locked"
}

func (e LoginLockedError) Unwrap() error {
	return ErrLoginLocked
}
