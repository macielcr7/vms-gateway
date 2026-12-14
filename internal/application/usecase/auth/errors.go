package auth

import (
	"errors"
	"time"
)

var ErrLoginLocked = errors.New("login_locked")

// ErrRefreshNotCurrent means the session changed before its refresh token could be rotated.
var ErrRefreshNotCurrent = errors.New("refresh_not_current")

var ErrPasswordChangeRequired = errors.New("password_change_required")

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
