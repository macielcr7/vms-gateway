package role

import (
	"testing"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
)

func TestNewRole_InvalidWhitespace(t *testing.T) {
	_, err := NewRole("   ")
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestNewRole_Ok(t *testing.T) {
	r, err := NewRole("admin")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Status != status.EntityStatusActive {
		t.Fatalf("expected default status active")
	}
}
