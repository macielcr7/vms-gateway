package rolepermission

import "testing"

func TestRolePermissionPatch_Empty(t *testing.T) {
	var p RolePermissionPatch
	if p.RoleID != nil {
		t.Fatalf("expected nil")
	}
}
