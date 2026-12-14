package fleetinventory

import (
	"context"
	"errors"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	snapshotentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_snapshot"
)

// ErrUnsupported identifies an older database service during rolling upgrades.
var ErrUnsupported = errors.New("fleet inventory batch unavailable on this database version")

type Filter struct {
	DeviceType, Status, Query              string
	AttentionOnly, OfflineFirst, WithAlert bool
	LastAlertSeverity, LastAlertState      string
	Limit                                  uint32
	Offset, AfterID                        uint64
	AfterStatus                            string
	SkipTotal                              bool
}

type Item struct {
	Catalog        snapshotentity.Snapshot
	UpdatedAt      time.Time
	LastAlert      *alertentity.Alert
	LatestSnapshot *snapshotentity.Snapshot
}

type Repository interface {
	ListFleetInventory(context.Context, requestcontext.RequestContext, Filter) ([]Item, uint64, error)
}
