package iam

import (
	"context"
	"testing"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

func TestPermissions_GetPermission_UnavailableWhenNilRepo(t *testing.T) {
	uc := Usecase{}
	_, err := uc.GetPermission(context.Background(), requestcontext.RequestContext{}, 1)
	if err == nil {
		t.Fatalf("expected error")
	}
}
