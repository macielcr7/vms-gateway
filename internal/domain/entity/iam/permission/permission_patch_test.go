package permission

import "testing"

func TestPermissionPatch_Empty(t *testing.T) {
	var p PermissionPatch
	if p.Permission != nil {
		t.Fatalf("expected nil")
	}
}
