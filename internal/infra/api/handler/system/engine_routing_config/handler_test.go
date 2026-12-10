package engine_routing_config

import (
	"testing"

	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
)

func TestNew_AssignsContext(t *testing.T) {
	ctx := &shared.Context{}
	handler := New(ctx)
	if handler.ctx != ctx {
		t.Fatalf("handler.ctx=%p want=%p", handler.ctx, ctx)
	}
}
