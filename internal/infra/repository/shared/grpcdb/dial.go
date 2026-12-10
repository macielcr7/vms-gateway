package grpcdb

import (
	"context"
	"fmt"
	"time"

	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	grpcmeta "github.com/macielcr7/vms-gateway/internal/infra/service/shared/grpcmeta"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	corepb "github.com/macielcr7/vms-proto-go/gen/database/core"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	idempotencypb "github.com/macielcr7/vms-proto-go/gen/database/idempotency"
	leasepb "github.com/macielcr7/vms-proto-go/gen/database/lease"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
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
		rpcTimeout = 5 * time.Second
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
		return DialResult{}, fmt.Errorf("dial vms-database: %w", err)
	}

	client := &Client{
		Core:        corepb.NewVmsDatabaseCoreServiceClient(conn),
		Catalog:     catalogpb.NewVmsDatabaseCatalogServiceClient(conn),
		IAM:         iampb.NewVmsDatabaseIamServiceClient(conn),
		Idempotency: idempotencypb.NewVmsDatabaseIdempotencyServiceClient(conn),
		Lease:       leasepb.NewVmsDatabaseLeaseServiceClient(conn),
		Media:       mediapb.NewVmsDatabaseMediaServiceClient(conn),
		Auth:        authpb.NewVmsDatabaseAuthServiceClient(conn),
		System:      systempb.NewVmsDatabaseSystemServiceClient(conn),
	}
	return DialResult{
		Conn:   conn,
		Client: client,
	}, nil
}
