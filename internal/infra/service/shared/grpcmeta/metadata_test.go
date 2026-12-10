package grpcmeta

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func TestUnaryClientCorrelationInterceptor_AddsHeader(t *testing.T) {
	interceptor := UnaryClientCorrelationInterceptor(middleware.CorrelationIDFromContext)
	ctx := middleware.WithCorrelationID(context.Background(), "cid-123")

	err := interceptor(ctx, "/database.Media/GetRecording", nil, nil, nil, func(callCtx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
		md, ok := metadata.FromOutgoingContext(callCtx)
		if !ok {
			t.Fatalf("expected outgoing metadata")
		}
		if got := md.Get(correlationIDHeader); len(got) != 1 || got[0] != "cid-123" {
			t.Fatalf("x-correlation-id=%v want [cid-123]", got)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("interceptor() err=%v", err)
	}
}

func TestUnaryClientCorrelationInterceptor_KeepsContextWithoutHeaderWhenMissing(t *testing.T) {
	interceptor := UnaryClientCorrelationInterceptor(middleware.CorrelationIDFromContext)

	err := interceptor(context.Background(), "/database.Media/GetRecording", nil, nil, nil, func(callCtx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
		md, ok := metadata.FromOutgoingContext(callCtx)
		if !ok {
			return nil
		}
		if got := md.Get(correlationIDHeader); len(got) != 0 {
			t.Fatalf("x-correlation-id=%v want empty", got)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("interceptor() err=%v", err)
	}
}
