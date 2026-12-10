package auth

import (
	"errors"
	"testing"
	"time"
)

func TestNewLoginLockedError_EnforcesMinimumRetryAfter(t *testing.T) {
	err := NewLoginLockedError(100 * time.Millisecond)
	if err.RetryAfter != time.Second {
		t.Fatalf("RetryAfter=%v want=%v", err.RetryAfter, time.Second)
	}
}

func TestLoginLockedError_ImplementsErrorChain(t *testing.T) {
	err := NewLoginLockedError(5 * time.Second)
	if err.Error() != "login temporarily locked" {
		t.Fatalf("Error()=%q", err.Error())
	}
	if !errors.Is(err, ErrLoginLocked) {
		t.Fatalf("expected errors.Is(err, ErrLoginLocked)")
	}
}
