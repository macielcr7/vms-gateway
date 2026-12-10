package grpcengine

import (
	"context"
	"fmt"
	"time"

	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	grpcmeta "github.com/macielcr7/vms-gateway/internal/infra/service/shared/grpcmeta"
	enginepb "github.com/macielcr7/vms-proto-go/gen/engine"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type DialResult struct {
	Conn   *grpc.ClientConn
	Client *Client
}

func Dial(ctx context.Context, addr string, dialTimeout, rpcTimeout time.Duration) (DialResult, error) {
	dialCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	if rpcTimeout <= 0 {
		rpcTimeout = 10 * time.Second
	}

	conn, err := grpc.DialContext(
		dialCtx,
		addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		grpc.WithChainUnaryInterceptor(
			grpcmeta.UnaryClientCorrelationInterceptor(middleware.CorrelationIDFromContext),
			grpcmeta.UnaryClientTimeout(rpcTimeout),
		),
	)
	if err != nil {
		return DialResult{}, fmt.Errorf("dial vms-engine: %w", err)
	}

	svc := enginepb.NewVmsEngineServiceClient(conn)
	return DialResult{Conn: conn, Client: &Client{svc: svc}}, nil
}
