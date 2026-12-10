package permission

import "testing"

func TestNewPermission_InvalidWhitespace(t *testing.T) {
	_, err := NewPermission("   ")
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestNewPermission_Ok(t *testing.T) {
	_, err := NewPermission("dvrs.read")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
