package role

import "testing"

func TestRolePatch_Empty(t *testing.T) {
	var p RolePatch
	if p.Name != nil {
		t.Fatalf("expected nil")
	}
}
