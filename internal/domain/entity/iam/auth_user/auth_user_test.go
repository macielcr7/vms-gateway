package authuser

import "testing"

func TestAuthUser_Zero(t *testing.T) {
	var u AuthUser
	if u.UserID != 0 {
		t.Fatalf("expected zero")
	}
}
