package user

import (
	"errors"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/validation"
)

func TestNewUser_Invalid(t *testing.T) {
	_, err := NewUser("", "bad", "", 0)
	if err == nil {
		t.Fatalf("expected error")
	}
	if !errors.Is(err, validation.ErrValidation) {
		t.Fatalf("expected validation error, got %v", err)
	}
}

func TestNewUser_InvalidWhitespace(t *testing.T) {
	_, err := NewUser("   ", "   ", "   ", 1)
	if err == nil {
		t.Fatalf("expected error")
	}
	if !errors.Is(err, validation.ErrValidation) {
		t.Fatalf("expected validation error, got %v", err)
	}
}

func TestNewUser_Ok(t *testing.T) {
	u, err := NewUser("user", "a@b.com", "User Name", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if u.Status != status.EntityStatusActive {
		t.Fatalf("expected default status active")
	}
}
