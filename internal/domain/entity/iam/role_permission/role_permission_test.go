package rolepermission

import "testing"

func TestRolePermission_Validate(t *testing.T) {
	var rp RolePermission
	if err := rp.Validate(); err == nil {
		t.Fatalf("expected error")
	}
}
