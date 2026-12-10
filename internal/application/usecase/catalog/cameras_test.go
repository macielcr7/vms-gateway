package catalog

import (
	"context"
	"testing"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

func TestCameras_GetCamera_UnavailableWhenNilRepo(t *testing.T) {
	uc := Usecase{}
	_, err := uc.GetCamera(context.Background(), requestcontext.RequestContext{}, 1)
	if err == nil {
		t.Fatalf("expected error")
	}
}
