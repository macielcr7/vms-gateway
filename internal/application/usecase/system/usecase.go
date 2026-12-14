package system

import (
	"context"

	routingservice "github.com/macielcr7/vms-gateway/internal/application/service/routing"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	leaserepo "github.com/macielcr7/vms-gateway/internal/domain/repository/lease/dvr_engine_lease"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	configrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/config"
	devicehealtheventrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/device_health_event"
	devicehealthsnapshotrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/device_health_snapshot"
	eventrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/event"
	externaleventrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/external_event"
	fleetrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/fleet_inventory"
	webhookrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/webhook"
)

type DvrCounter interface {
	CountDvrs(ctx context.Context, rctx requestcontext.RequestContext, status, manufacturer, query string) (uint64, error)
	ListDvrs(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, status dvrentity.DvrStatus, manufacturer string) ([]dvrentity.Dvr, pagination.Meta, error)
}

type CameraCounter interface {
	CountCameras(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64, status string, channel *uint32, query string) (uint64, error)
	ListCameras(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, dvrID uint64, status cameraentity.CameraStatus, channel uint32) ([]cameraentity.Camera, pagination.Meta, error)
}

type ActivityLogCounter interface {
	CountActivityLogs(ctx context.Context, rctx requestcontext.RequestContext, filter activitylogrepo.ListFilter) (uint64, error)
}

type AlertCounter interface {
	CountAlerts(ctx context.Context, rctx requestcontext.RequestContext, filter alertrepo.ListFilter) (uint64, error)
}

type Usecase struct {
	Alerts                alertrepo.Repository
	Events                eventrepo.Repository
	ExternalEvents        externaleventrepo.Repository
	DeviceHealthEvents    devicehealtheventrepo.Repository
	Connectivity          devicehealtheventrepo.ConnectivityReporter
	Storage               devicehealtheventrepo.StorageReporter
	DeviceHealthSnapshots devicehealthsnapshotrepo.Repository
	FleetInventory        fleetrepo.Repository
	Webhooks              webhookrepo.Repository
	AlertCounts           AlertCounter
	Configs               configrepo.Repository
	Dvrs                  DvrCounter
	Cameras               CameraCounter
	ActivityLogs          ActivityLogCounter
	ActivityLogWrites     activitylogrepo.Repository
	Leases                leaserepo.Repository
	EngineDirectory       routingservice.EngineDirectory
}
