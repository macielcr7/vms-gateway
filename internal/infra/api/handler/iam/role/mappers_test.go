package role

import (
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func TestToOpenAPIRole_OptionalFields(t *testing.T) {
	created := time.Date(2026, 2, 28, 10, 0, 0, 0, time.FixedZone("X", -3*60*60))

	out := toOpenAPIRole(role.Role{
		ID:          1,
		Name:        "admin",
		Description: "desc",
		Status:      status.EntityStatusActive,
		CreatedAt:   created,
	})
	if out.Id != 1 || out.Name != "admin" || out.Status != openapi.RoleStatusActive {
		t.Fatalf("unexpected fields: %+v", out)
	}
	if out.Description == nil || *out.Description != "desc" {
		t.Fatalf("expected description")
	}
	if out.CreatedAt == nil || out.CreatedAt.Location() != time.UTC {
		t.Fatalf("expected created_at in UTC")
	}
}
