package permission

import (
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/permission"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func TestToOpenAPIPermission_OptionalFields(t *testing.T) {
	created := time.Date(2026, 2, 28, 10, 0, 0, 0, time.FixedZone("X", -3*60*60))

	out := toOpenAPIPermission(permission.Permission{
		ID:          1,
		Permission:  "dvrs.read",
		Description: "desc",
		Status:      status.EntityStatusActive,
		CreatedAt:   created,
	})

	if out.Id != 1 || out.Permission != "dvrs.read" || out.Status != openapi.PermissionStatusActive {
		t.Fatalf("unexpected fields: %+v", out)
	}
	if out.Description == nil || *out.Description != "desc" {
		t.Fatalf("expected description")
	}
	if out.CreatedAt == nil || out.CreatedAt.Location() != time.UTC {
		t.Fatalf("expected created_at in UTC")
	}
}
