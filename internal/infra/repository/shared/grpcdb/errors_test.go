package grpcdb

import (
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestMapGRPCError(t *testing.T) {
	if got := MapGRPCError(status.Error(codes.NotFound, "x")); got != interfaces.ErrNotFound {
		t.Fatalf("expected not_found, got %v", got)
	}
	for _, code := range []codes.Code{codes.FailedPrecondition, codes.Aborted} {
		if got := MapGRPCError(status.Error(code, "stale")); got != interfaces.ErrConflict {
			t.Fatalf("%s: expected conflict, got %v", code, got)
		}
	}
}
