package grpcmeta

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type stalledHealth struct {
	healthpb.UnimplementedHealthServer
	cancelled chan error
}

func (s *stalledHealth) Check(ctx context.Context, _ *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	<-ctx.Done()
	s.cancelled <- ctx.Err()
	return nil, ctx.Err()
}

func TestUnaryClientTimeoutCancelsStalledRPC(t *testing.T) {
	listener := bufconn.Listen(64 << 10)
	server := grpc.NewServer()
	stalled := &stalledHealth{cancelled: make(chan error, 1)}
	healthpb.RegisterHealthServer(server, stalled)
	go func() { _ = server.Serve(listener) }()
	defer server.Stop()

	connect, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := grpc.DialContext(connect, "passthrough:///{}", grpc.WithBlock(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
		grpc.WithUnaryInterceptor(UnaryClientTimeout(100*time.Millisecond)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, err = healthpb.NewHealthClient(conn).Check(context.Background(), &healthpb.HealthCheckRequest{})
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("stalled RPC returned %v", err)
	}
	select {
	case err := <-stalled.cancelled:
		if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("transport did not cancel the stalled handler")
	}
}

func TestUnaryClientTimeoutPreservesShorterCallerDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	want, _ := ctx.Deadline()
	err := UnaryClientTimeout(5*time.Second)(ctx, "/test", nil, nil, nil,
		func(rpcCtx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
			if got, _ := rpcCtx.Deadline(); !got.Equal(want) {
				t.Fatalf("deadline=%v want %v", got, want)
			}
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
}
