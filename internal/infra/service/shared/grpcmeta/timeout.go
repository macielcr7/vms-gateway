package grpcmeta

import (
	"context"
	"time"

	"google.golang.org/grpc"
)

// UnaryClientTimeout bounds every RPC while preserving a caller's shorter deadline.
func UnaryClientTimeout(timeout time.Duration) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, resp any, conn *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= timeout {
			return invoke(ctx, method, req, resp, conn, opts...)
		}
		rpcCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return invoke(rpcCtx, method, req, resp, conn, opts...)
	}
}
