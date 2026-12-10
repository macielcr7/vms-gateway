package devicehealthsnapshot

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	devicehealthsnapshotentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_snapshot"
)

type Repository interface {
	GetDeviceHealthSnapshots(ctx context.Context, rctx requestcontext.RequestContext, refs []devicehealthsnapshotentity.Ref) ([]devicehealthsnapshotentity.Snapshot, error)
	UpsertDeviceHealthSnapshots(ctx context.Context, rctx requestcontext.RequestContext, items []devicehealthsnapshotentity.Snapshot) ([]devicehealthsnapshotentity.Snapshot, error)
}
