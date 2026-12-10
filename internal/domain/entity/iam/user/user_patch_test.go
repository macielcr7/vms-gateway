package user

import "testing"

func TestUserPatch_Empty(t *testing.T) {
	var p UserPatch
	if p.Username != nil {
		t.Fatalf("expected nil")
	}
}
