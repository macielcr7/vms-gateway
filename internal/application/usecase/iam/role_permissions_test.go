package iam

import (
	"context"
	"testing"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

func TestRolePermissions_GetRolePermission_UnavailableWhenNilRepo(t *testing.T) {
	uc := Usecase{}
	_, err := uc.GetRolePermission(context.Background(), requestcontext.RequestContext{}, 1)
	if err == nil {
		t.Fatalf("expected error")
	}
}
