package system

import (
	"context"
	"errors"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	fleetrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/fleet_inventory"
)

const (
	defaultFleetAttentionLimit = uint32(5)
	maxFleetAttentionLimit     = uint32(20)
)

type FleetAttention struct {
	Dvrs    []FleetAttentionDvr
	Cameras []FleetAttentionCamera
}

type FleetAttentionDvr struct {
	ID           uint64
	Name         string
	Status       dvrentity.DvrStatus
	Manufacturer string
	Model        string
	SerialNumber string
	LastAlert    *alertentity.Alert
}

type FleetAttentionCamera struct {
	ID        uint64
	DvrID     uint64
	Channel   uint32
	Name      string
	Status    cameraentity.CameraStatus
	Model     string
	LastAlert *alertentity.Alert
}

func (u Usecase) ListFleetAttention(ctx context.Context, rctx requestcontext.RequestContext, limit uint32) (FleetAttention, error) {
	if limit == 0 {
		limit = defaultFleetAttentionLimit
	}
	if limit > maxFleetAttentionLimit {
		return FleetAttention{}, interfaces.ErrInvalidArgument
	}

	if u.FleetInventory != nil {
		batch, err := u.fleetAttentionBatch(ctx, rctx, limit)
		if !errors.Is(err, fleetrepo.ErrUnsupported) {
			return batch, err
		}
	}
	if u.Dvrs == nil || u.Cameras == nil || u.Alerts == nil {
		return FleetAttention{}, interfaces.ErrUnavailable
	}
	dvrs, err := u.listAttentionDvrs(ctx, rctx, limit)
	if err != nil {
		return FleetAttention{}, err
	}

	cameras, err := u.listAttentionCameras(ctx, rctx, limit)
	if err != nil {
		return FleetAttention{}, err
	}

	return FleetAttention{
		Dvrs:    dvrs,
		Cameras: cameras,
	}, nil
}

func (u Usecase) fleetAttentionBatch(ctx context.Context, rctx requestcontext.RequestContext, limit uint32) (FleetAttention, error) {
	f := fleetrepo.Filter{DeviceType: "dvr", Limit: limit, AttentionOnly: true, OfflineFirst: true, SkipTotal: true}
	dvrs, _, err := u.FleetInventory.ListFleetInventory(ctx, rctx, f)
	if err != nil {
		return FleetAttention{}, err
	}
	f.DeviceType = "camera"
	cameras, _, err := u.FleetInventory.ListFleetInventory(ctx, rctx, f)
	if err != nil {
		return FleetAttention{}, err
	}
	out := FleetAttention{Dvrs: make([]FleetAttentionDvr, 0, len(dvrs)), Cameras: make([]FleetAttentionCamera, 0, len(cameras))}
	for _, item := range dvrs {
		c := item.Catalog
		out.Dvrs = append(out.Dvrs, FleetAttentionDvr{
			ID: c.ResourceID, Name: c.Name, Status: dvrentity.DvrStatus(c.Status), LastAlert: item.LastAlert,
			Manufacturer: fleetString(c.Manufacturer), Model: fleetString(c.Model), SerialNumber: fleetString(c.SerialNumber),
		})
	}
	for _, item := range cameras {
		c := item.Catalog
		if c.DvrID == nil || c.Channel == nil {
			return FleetAttention{}, interfaces.ErrUnavailable
		}
		out.Cameras = append(out.Cameras, FleetAttentionCamera{
			ID: c.ResourceID, Name: c.Name, Status: cameraentity.CameraStatus(c.Status), LastAlert: item.LastAlert,
			DvrID: *c.DvrID, Channel: *c.Channel, Model: fleetString(c.Model),
		})
	}
	return out, nil
}

func (u Usecase) listAttentionDvrs(ctx context.Context, rctx requestcontext.RequestContext, limit uint32) ([]FleetAttentionDvr, error) {
	items, err := u.listDvrsByStatuses(ctx, rctx, limit, dvrentity.DvrStatusOffline, dvrentity.DvrStatusError)
	if err != nil {
		return nil, err
	}

	out := make([]FleetAttentionDvr, 0, len(items))
	for _, item := range items {
		lastAlert, err := u.findLatestResourceAlert(ctx, rctx, "dvr", item.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, FleetAttentionDvr{
			ID:           item.ID,
			Name:         item.Name,
			Status:       item.Status,
			Manufacturer: item.Manufacturer,
			Model:        item.Model,
			SerialNumber: item.SerialNumber,
			LastAlert:    lastAlert,
		})
	}
	return out, nil
}

func (u Usecase) listAttentionCameras(ctx context.Context, rctx requestcontext.RequestContext, limit uint32) ([]FleetAttentionCamera, error) {
	items, err := u.listCamerasByStatuses(ctx, rctx, limit, cameraentity.CameraStatusOffline, cameraentity.CameraStatusError)
	if err != nil {
		return nil, err
	}

	out := make([]FleetAttentionCamera, 0, len(items))
	for _, item := range items {
		lastAlert, err := u.findLatestResourceAlert(ctx, rctx, "camera", item.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, FleetAttentionCamera{
			ID:        item.ID,
			DvrID:     item.DvrID,
			Channel:   item.Channel,
			Name:      item.Name,
			Status:    item.Status,
			Model:     item.Model,
			LastAlert: lastAlert,
		})
	}
	return out, nil
}

func (u Usecase) listDvrsByStatuses(ctx context.Context, rctx requestcontext.RequestContext, limit uint32, statuses ...dvrentity.DvrStatus) ([]dvrentity.Dvr, error) {
	out := make([]dvrentity.Dvr, 0, limit)
	seen := make(map[uint64]struct{})
	for _, status := range statuses {
		remaining := limit - uint32(len(out))
		if remaining == 0 {
			break
		}
		items, _, err := u.Dvrs.ListDvrs(ctx, rctx, pagination.Pagination{Page: 1, PerPage: remaining}, status, "")
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if _, ok := seen[item.ID]; ok {
				continue
			}
			seen[item.ID] = struct{}{}
			out = append(out, item)
			if uint32(len(out)) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (u Usecase) listCamerasByStatuses(ctx context.Context, rctx requestcontext.RequestContext, limit uint32, statuses ...cameraentity.CameraStatus) ([]cameraentity.Camera, error) {
	out := make([]cameraentity.Camera, 0, limit)
	seen := make(map[uint64]struct{})
	for _, status := range statuses {
		remaining := limit - uint32(len(out))
		if remaining == 0 {
			break
		}
		items, _, err := u.Cameras.ListCameras(ctx, rctx, pagination.Pagination{Page: 1, PerPage: remaining}, 0, status, 0)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if _, ok := seen[item.ID]; ok {
				continue
			}
			seen[item.ID] = struct{}{}
			out = append(out, item)
			if uint32(len(out)) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (u Usecase) findLatestResourceAlert(ctx context.Context, rctx requestcontext.RequestContext, resourceType string, resourceID uint64) (*alertentity.Alert, error) {
	filter := alertrepo.ListFilter{
		ResourceType: &resourceType,
		ResourceID:   &resourceID,
		Limit:        1,
		Offset:       0,
	}
	items, err := u.ListAlerts(ctx, rctx, filter)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, nil
	}
	item := items[0]
	return &item, nil
}
