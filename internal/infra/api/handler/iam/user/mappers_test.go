package user

import (
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func TestToOpenAPIUser_OptionalFields(t *testing.T) {
	created := time.Date(2026, 2, 28, 10, 0, 0, 0, time.FixedZone("X", -3*60*60))

	out := toOpenAPIUser(user.User{
		ID:                  1,
		Username:            "u",
		Email:               "u@example.com",
		FullName:            "User",
		RoleID:              2,
		Status:              status.EntityStatusActive,
		Department:          "dep",
		Phone:               "123",
		AvatarURL:           "http://example/a.png",
		ForcePasswordChange: true,
		CreatedAt:           created,
	})

	if out.Id != 1 || out.Username != "u" || string(out.Email) != "u@example.com" || out.RoleId != 2 || out.Status != openapi.UserStatusActive {
		t.Fatalf("unexpected fields: %+v", out)
	}

	if out.Department == nil || *out.Department != "dep" {
		t.Fatalf("expected department")
	}
	if out.Phone == nil || *out.Phone != "123" {
		t.Fatalf("expected phone")
	}
	if out.AvatarUrl == nil || *out.AvatarUrl != "http://example/a.png" {
		t.Fatalf("expected avatar_url")
	}
	if out.ForcePasswordChange == nil || *out.ForcePasswordChange != true {
		t.Fatalf("expected force_password_change=true")
	}
	if out.CreatedAt == nil || out.CreatedAt.Location() != time.UTC {
		t.Fatalf("expected created_at in UTC")
	}
}
