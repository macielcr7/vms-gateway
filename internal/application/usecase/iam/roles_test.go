package iam

import (
	"context"
	"testing"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

func TestRoles_GetRole_UnavailableWhenNilRepo(t *testing.T) {
	uc := Usecase{}
	_, err := uc.GetRole(context.Background(), requestcontext.RequestContext{}, 1)
	if err == nil {
		t.Fatalf("expected error")
	}
}
