package rolepermission

import (
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role_permission"
)

func TestToOpenAPIRolePermission_GrantedByOptional(t *testing.T) {
	created := time.Date(2026, 2, 28, 10, 0, 0, 0, time.FixedZone("X", -3*60*60))

	out := toOpenAPIRolePermission(rolepermission.RolePermission{
		ID:           1,
		RoleID:       2,
		PermissionID: 3,
		GrantedBy:    0,
		CreatedAt:    created,
	})
	if out.GrantedBy != nil {
		t.Fatalf("expected granted_by omitted")
	}
	if out.CreatedAt == nil || out.CreatedAt.Location() != time.UTC {
		t.Fatalf("expected created_at in UTC")
	}

	out2 := toOpenAPIRolePermission(rolepermission.RolePermission{
		ID:           1,
		RoleID:       2,
		PermissionID: 3,
		GrantedBy:    9,
	})
	if out2.GrantedBy == nil || *out2.GrantedBy != 9 {
		t.Fatalf("expected granted_by=9")
	}
}
