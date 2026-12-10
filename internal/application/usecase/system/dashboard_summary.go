package system

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
)

type DeviceStatusCounts struct {
	Active   uint64
	Inactive uint64
	Error    uint64
	Offline  uint64
}

type DashboardSummary struct {
	DvrsTotal       uint64
	CamerasTotal    uint64
	OpenAlerts      uint64
	AuthEvents      uint64
	DvrsByStatus    DeviceStatusCounts
	CamerasByStatus DeviceStatusCounts
}

func (u Usecase) GetDashboardSummary(ctx context.Context, rctx requestcontext.RequestContext) (DashboardSummary, error) {
	if u.Dvrs == nil || u.Cameras == nil || u.AlertCounts == nil || u.ActivityLogs == nil {
		return DashboardSummary{}, interfaces.ErrUnavailable
	}

	unresolved := false

	dvrsTotal, err := u.Dvrs.CountDvrs(ctx, rctx, "", "", "")
	if err != nil {
		return DashboardSummary{}, err
	}

	camerasTotal, err := u.Cameras.CountCameras(ctx, rctx, 0, "", nil, "")
	if err != nil {
		return DashboardSummary{}, err
	}

	dvrsByStatus, err := countDvrStatuses(ctx, rctx, u.Dvrs)
	if err != nil {
		return DashboardSummary{}, err
	}

	camerasByStatus, err := countCameraStatuses(ctx, rctx, u.Cameras)
	if err != nil {
		return DashboardSummary{}, err
	}

	openAlerts, err := u.AlertCounts.CountAlerts(ctx, rctx, alertrepo.ListFilter{Resolved: &unresolved})
	if err != nil {
		return DashboardSummary{}, err
	}

	authEvents, err := u.ActivityLogs.CountActivityLogs(ctx, rctx, activitylogrepo.ListFilter{})
	if err != nil {
		return DashboardSummary{}, err
	}

	return DashboardSummary{
		DvrsTotal:       dvrsTotal,
		CamerasTotal:    camerasTotal,
		OpenAlerts:      openAlerts,
		AuthEvents:      authEvents,
		DvrsByStatus:    dvrsByStatus,
		CamerasByStatus: camerasByStatus,
	}, nil
}

func countDvrStatuses(ctx context.Context, rctx requestcontext.RequestContext, counter DvrCounter) (DeviceStatusCounts, error) {
	active, err := counter.CountDvrs(ctx, rctx, string(dvrentity.DvrStatusActive), "", "")
	if err != nil {
		return DeviceStatusCounts{}, err
	}
	inactive, err := counter.CountDvrs(ctx, rctx, string(dvrentity.DvrStatusInactive), "", "")
	if err != nil {
		return DeviceStatusCounts{}, err
	}
	errored, err := counter.CountDvrs(ctx, rctx, string(dvrentity.DvrStatusError), "", "")
	if err != nil {
		return DeviceStatusCounts{}, err
	}
	offline, err := counter.CountDvrs(ctx, rctx, string(dvrentity.DvrStatusOffline), "", "")
	if err != nil {
		return DeviceStatusCounts{}, err
	}
	return DeviceStatusCounts{
		Active:   active,
		Inactive: inactive,
		Error:    errored,
		Offline:  offline,
	}, nil
}

func countCameraStatuses(ctx context.Context, rctx requestcontext.RequestContext, counter CameraCounter) (DeviceStatusCounts, error) {
	active, err := counter.CountCameras(ctx, rctx, 0, string(cameraentity.CameraStatusActive), nil, "")
	if err != nil {
		return DeviceStatusCounts{}, err
	}
	inactive, err := counter.CountCameras(ctx, rctx, 0, string(cameraentity.CameraStatusInactive), nil, "")
	if err != nil {
		return DeviceStatusCounts{}, err
	}
	errored, err := counter.CountCameras(ctx, rctx, 0, string(cameraentity.CameraStatusError), nil, "")
	if err != nil {
		return DeviceStatusCounts{}, err
	}
	offline, err := counter.CountCameras(ctx, rctx, 0, string(cameraentity.CameraStatusOffline), nil, "")
	if err != nil {
		return DeviceStatusCounts{}, err
	}
	return DeviceStatusCounts{
		Active:   active,
		Inactive: inactive,
		Error:    errored,
		Offline:  offline,
	}, nil
}
