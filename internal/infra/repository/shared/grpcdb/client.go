package grpcdb

import (
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	corepb "github.com/macielcr7/vms-proto-go/gen/database/core"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	idempotencypb "github.com/macielcr7/vms-proto-go/gen/database/idempotency"
	leasepb "github.com/macielcr7/vms-proto-go/gen/database/lease"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
)

type Client struct {
	Core        corepb.VmsDatabaseCoreServiceClient
	Catalog     catalogpb.VmsDatabaseCatalogServiceClient
	IAM         iampb.VmsDatabaseIamServiceClient
	Idempotency idempotencypb.VmsDatabaseIdempotencyServiceClient
	Lease       leasepb.VmsDatabaseLeaseServiceClient
	Media       mediapb.VmsDatabaseMediaServiceClient
	Auth        authpb.VmsDatabaseAuthServiceClient
	System      systempb.VmsDatabaseSystemServiceClient
}
