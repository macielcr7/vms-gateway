package system

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	devicehealthsnapshotentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_snapshot"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	fleetrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/fleet_inventory"
)

type FleetInventoryDeviceType string

const (
	FleetInventoryDeviceTypeDvr    FleetInventoryDeviceType = "dvr"
	FleetInventoryDeviceTypeCamera FleetInventoryDeviceType = "camera"
)

type FleetInventoryFilter struct {
	DeviceType        FleetInventoryDeviceType
	Status            string
	Query             string
	AttentionOnly     bool
	WithAlert         bool
	LastAlertSeverity string
	LastAlertState    string
	Pagination        pagination.Pagination
}

type FleetInventory struct {
	Items []FleetInventoryItem
	Meta  pagination.Meta
}

type FleetInventoryItem struct {
	ID             uint64
	DeviceType     FleetInventoryDeviceType
	Name           string
	Status         string
	DvrID          *uint64
	Channel        *uint32
	Manufacturer   *string
	Model          *string
	SerialNumber   *string
	UpdatedAt      time.Time
	LastAlert      *alertentity.Alert
	LatestSnapshot *devicehealthsnapshotentity.Snapshot
}

const fleetInventoryExportPageSize uint32 = 100

func (u Usecase) ListFleetInventory(ctx context.Context, rctx requestcontext.RequestContext, filter FleetInventoryFilter) (FleetInventory, error) {
	return u.listFleetPage(ctx, rctx, filter, nil)
}

func (u Usecase) listFleetPage(ctx context.Context, rctx requestcontext.RequestContext, filter FleetInventoryFilter, after *FleetInventoryItem) (FleetInventory, error) {
	if err := ctx.Err(); err != nil {
		return FleetInventory{}, err
	}
	capturedAt := time.Now().UTC()

	if filter.Pagination.Page == 0 {
		filter.Pagination.Page = 1
	}
	if filter.Pagination.PerPage == 0 {
		filter.Pagination.PerPage = 20
	}
	filter.Pagination.PerPage = min(filter.Pagination.PerPage, fleetInventoryExportPageSize)
	filter.Query = strings.TrimSpace(filter.Query)
	filter.LastAlertSeverity = strings.TrimSpace(filter.LastAlertSeverity)
	filter.LastAlertState = strings.TrimSpace(filter.LastAlertState)
	filter.Pagination.Query = filter.Query

	lastAlertSeverity, err := parseFleetInventoryAlertSeverity(filter.LastAlertSeverity)
	if err != nil {
		return FleetInventory{}, err
	}
	lastAlertState, err := parseFleetInventoryAlertState(filter.LastAlertState)
	if err != nil {
		return FleetInventory{}, err
	}
	lastAlertFilter := fleetInventoryLastAlertFilter{
		WithAlert: filter.WithAlert,
		Severity:  lastAlertSeverity,
		State:     lastAlertState,
	}

	deviceType := normalizeFleetInventoryDeviceType(filter.DeviceType)
	if deviceType == "" {
		deviceType = FleetInventoryDeviceTypeDvr
	}

	if u.FleetInventory != nil {
		status := strings.ToLower(strings.TrimSpace(filter.Status))
		if filter.AttentionOnly || status == "unspecified" {
			status = ""
		}
		if _, err := parseFleetInventoryDvrStatus(status); err != nil {
			return FleetInventory{}, err
		}
		p := filter.Pagination
		req := fleetrepo.Filter{
			DeviceType: string(deviceType), Status: status, Query: filter.Query, AttentionOnly: filter.AttentionOnly,
			WithAlert: filter.WithAlert, LastAlertSeverity: strings.ToLower(filter.LastAlertSeverity), LastAlertState: strings.ToLower(filter.LastAlertState),
			Limit: p.PerPage, Offset: uint64(p.Page-1) * uint64(p.PerPage),
		}
		if after != nil {
			req.AfterID, req.AfterStatus, req.Offset, req.SkipTotal = after.ID, after.Status, 0, true
		}
		page, err := u.fleetPageBatch(ctx, rctx, req, p.Page)
		if !errors.Is(err, fleetrepo.ErrUnsupported) {
			return page, err
		}
	}

	// Rolling upgrades can temporarily route to a pre-batch database.
	if u.Dvrs == nil || u.Cameras == nil || u.Alerts == nil {
		return FleetInventory{}, interfaces.ErrUnavailable
	}
	switch deviceType {
	case FleetInventoryDeviceTypeDvr:
		if lastAlertFilter.Enabled() {
			statuses, err := resolveFleetInventoryDvrStatuses(filter.Status, filter.AttentionOnly)
			if err != nil {
				return FleetInventory{}, err
			}
			return u.listFleetInventoryDvrsWithLastAlertFilter(ctx, rctx, filter.Pagination, statuses, lastAlertFilter, capturedAt)
		}
		if filter.AttentionOnly {
			return u.listFleetInventoryAttentionDvrs(ctx, rctx, filter.Pagination, capturedAt)
		}
		status, err := parseFleetInventoryDvrStatus(filter.Status)
		if err != nil {
			return FleetInventory{}, err
		}
		return u.listFleetInventoryDvrs(ctx, rctx, filter.Pagination, status, capturedAt)
	case FleetInventoryDeviceTypeCamera:
		if lastAlertFilter.Enabled() {
			statuses, err := resolveFleetInventoryCameraStatuses(filter.Status, filter.AttentionOnly)
			if err != nil {
				return FleetInventory{}, err
			}
			return u.listFleetInventoryCamerasWithLastAlertFilter(ctx, rctx, filter.Pagination, statuses, lastAlertFilter, capturedAt)
		}
		if filter.AttentionOnly {
			return u.listFleetInventoryAttentionCameras(ctx, rctx, filter.Pagination, capturedAt)
		}
		status, err := parseFleetInventoryCameraStatus(filter.Status)
		if err != nil {
			return FleetInventory{}, err
		}
		return u.listFleetInventoryCameras(ctx, rctx, filter.Pagination, status, capturedAt)
	default:
		return FleetInventory{}, interfaces.ErrInvalidArgument
	}
}

func (u Usecase) fleetPageBatch(ctx context.Context, rctx requestcontext.RequestContext, req fleetrepo.Filter, page uint32) (FleetInventory, error) {
	items, total, err := u.FleetInventory.ListFleetInventory(ctx, rctx, req)
	if err != nil {
		return FleetInventory{}, err
	}
	out := FleetInventory{Items: make([]FleetInventoryItem, 0, len(items)), Meta: pagination.Meta{Page: page, PerPage: req.Limit, Total: total}}
	for i := range items {
		c := &items[i].Catalog
		snapshot := items[i].LatestSnapshot
		if snapshot == nil {
			snapshot = c
		}
		out.Items = append(out.Items, FleetInventoryItem{
			ID: c.ResourceID, DeviceType: FleetInventoryDeviceType(c.ResourceType), Name: c.Name, Status: c.Status,
			DvrID: c.DvrID, Channel: c.Channel, Manufacturer: c.Manufacturer, Model: c.Model, SerialNumber: c.SerialNumber,
			UpdatedAt: items[i].UpdatedAt.UTC(), LastAlert: items[i].LastAlert, LatestSnapshot: snapshot,
		})
	}
	return out, nil
}

// ExportFleetInventoryCSV preserves the in-process API. HTTP uses WriteFleetInventoryCSV.
func (u Usecase) ExportFleetInventoryCSV(ctx context.Context, rctx requestcontext.RequestContext, filter FleetInventoryFilter) ([]byte, error) {
	var buf bytes.Buffer
	if err := u.WriteFleetInventoryCSV(ctx, rctx, filter, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WriteFleetInventoryCSV loads the first page before committing any bytes.
func (u Usecase) WriteFleetInventoryCSV(ctx context.Context, rctx requestcontext.RequestContext, filter FleetInventoryFilter, dst io.Writer) error {
	filter.Pagination = pagination.Pagination{Page: 1, PerPage: fleetInventoryExportPageSize}
	out, err := u.listFleetPage(ctx, rctx, filter, nil)
	if err != nil {
		return err
	}
	total := out.Meta.Total
	writer := csv.NewWriter(dst)
	if err := writer.Write([]string{
		"device_type",
		"id",
		"name",
		"status",
		"dvr_id",
		"channel",
		"manufacturer",
		"model",
		"serial_number",
		"updated_at",
		"last_alert_type",
		"last_alert_severity",
		"last_alert_title",
		"last_alert_source",
		"last_alert_updated_at",
		"snapshot_source",
		"snapshot_captured_at",
		"snapshot_firmware_version",
	}); err != nil {
		return err
	}

	var written uint64
	for {
		for _, item := range out.Items {
			if err := ctx.Err(); err != nil {
				return err
			}
			record := []string{
				string(item.DeviceType),
				strconv.FormatUint(item.ID, 10),
				item.Name,
				item.Status,
				uint64PtrToCSV(item.DvrID),
				uint32PtrToCSV(item.Channel),
				fleetString(item.Manufacturer),
				fleetString(item.Model),
				fleetString(item.SerialNumber),
				formatCSVTime(item.UpdatedAt),
				"",
				"",
				"",
				"",
				"",
				"",
				"",
				"",
			}
			if item.LastAlert != nil {
				record[10] = item.LastAlert.AlertType
				record[11] = string(item.LastAlert.Severity)
				record[12] = item.LastAlert.Title
				record[13] = item.LastAlert.Source
				record[14] = formatCSVTime(item.LastAlert.UpdatedAt)
			}
			if item.LatestSnapshot != nil {
				record[15] = string(item.LatestSnapshot.Source)
				record[16] = formatCSVTime(item.LatestSnapshot.CapturedAt)
				record[17] = fleetString(item.LatestSnapshot.FirmwareVersion)
			}
			if err := writer.Write(record); err != nil {
				return err
			}
			written++
		}

		if err := ctx.Err(); err != nil {
			return err
		}
		writer.Flush()
		if err := writer.Error(); err != nil {
			return err
		}
		if written >= total || len(out.Items) == 0 {
			return nil
		}
		last := out.Items[len(out.Items)-1]
		filter.Pagination.Page++
		out, err = u.listFleetPage(ctx, rctx, filter, &last)
		if err != nil {
			return err
		}
	}
}

type fleetInventoryLastAlertFilter struct {
	WithAlert bool
	Severity  *alertentity.Severity
	State     *fleetInventoryAlertState
}

func (f fleetInventoryLastAlertFilter) Enabled() bool {
	return f.WithAlert || f.Severity != nil || f.State != nil
}

type fleetInventoryAlertState string

const (
	fleetInventoryAlertStateOpen         fleetInventoryAlertState = "open"
	fleetInventoryAlertStateAcknowledged fleetInventoryAlertState = "acknowledged"
	fleetInventoryAlertStateResolved     fleetInventoryAlertState = "resolved"
)

func (u Usecase) listFleetInventoryDvrs(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, status dvrentity.DvrStatus, capturedAt time.Time) (FleetInventory, error) {
	items, meta, err := u.Dvrs.ListDvrs(ctx, rctx, p, status, "")
	if err != nil {
		return FleetInventory{}, err
	}

	out := make([]FleetInventoryItem, 0, len(items))
	for _, item := range items {
		lastAlert, err := u.findLatestResourceAlert(ctx, rctx, "dvr", item.ID)
		if err != nil {
			return FleetInventory{}, err
		}
		out = append(out, buildFleetInventoryDvrItem(item, lastAlert, capturedAt))
	}
	out, err = u.materializeFleetInventorySnapshots(ctx, rctx, out)
	if err != nil {
		return FleetInventory{}, err
	}
	return FleetInventory{Items: out, Meta: meta}, nil
}

func (u Usecase) listFleetInventoryDvrsWithLastAlertFilter(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	p pagination.Pagination,
	statuses []dvrentity.DvrStatus,
	lastAlertFilter fleetInventoryLastAlertFilter,
	capturedAt time.Time,
) (FleetInventory, error) {
	offset := uint64(p.Page-1) * uint64(p.PerPage)
	pageItems := make([]FleetInventoryItem, 0, p.PerPage)
	var total uint64

	for _, status := range statuses {
		page := uint32(1)
		for {
			items, meta, err := u.Dvrs.ListDvrs(ctx, rctx, pagination.Pagination{
				Page:    page,
				PerPage: 100,
				Query:   p.Query,
			}, status, "")
			if err != nil {
				return FleetInventory{}, err
			}
			if len(items) == 0 {
				break
			}

			for _, item := range items {
				lastAlert, err := u.findLatestResourceAlert(ctx, rctx, "dvr", item.ID)
				if err != nil {
					return FleetInventory{}, err
				}
				if !matchesFleetInventoryLastAlertFilter(lastAlert, lastAlertFilter) {
					continue
				}

				total++
				if total <= offset {
					continue
				}
				if len(pageItems) >= int(p.PerPage) {
					continue
				}
				pageItems = append(pageItems, buildFleetInventoryDvrItem(item, lastAlert, capturedAt))
			}

			if uint64(meta.Page)*uint64(meta.PerPage) >= meta.Total {
				break
			}
			page++
		}
	}

	pageItems, err := u.materializeFleetInventorySnapshots(ctx, rctx, pageItems)
	if err != nil {
		return FleetInventory{}, err
	}
	return FleetInventory{
		Items: pageItems,
		Meta: pagination.Meta{
			Page:    p.Page,
			PerPage: p.PerPage,
			Total:   total,
		},
	}, nil
}

func (u Usecase) listFleetInventoryAttentionDvrs(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, capturedAt time.Time) (FleetInventory, error) {
	statuses := []dvrentity.DvrStatus{dvrentity.DvrStatusError, dvrentity.DvrStatusOffline}
	counts := make(map[dvrentity.DvrStatus]uint64, len(statuses))
	var total uint64
	for _, status := range statuses {
		count, err := u.Dvrs.CountDvrs(ctx, rctx, string(status), "", p.Query)
		if err != nil {
			return FleetInventory{}, err
		}
		counts[status] = count
		total += count
	}

	items, err := u.listAttentionDvrsPage(ctx, rctx, p, statuses, counts)
	if err != nil {
		return FleetInventory{}, err
	}

	out := make([]FleetInventoryItem, 0, len(items))
	for _, item := range items {
		lastAlert, err := u.findLatestResourceAlert(ctx, rctx, "dvr", item.ID)
		if err != nil {
			return FleetInventory{}, err
		}
		out = append(out, buildFleetInventoryDvrItem(item, lastAlert, capturedAt))
	}
	out, err = u.materializeFleetInventorySnapshots(ctx, rctx, out)
	if err != nil {
		return FleetInventory{}, err
	}
	return FleetInventory{
		Items: out,
		Meta: pagination.Meta{
			Page:    p.Page,
			PerPage: p.PerPage,
			Total:   total,
		},
	}, nil
}

func (u Usecase) listFleetInventoryCameras(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, status cameraentity.CameraStatus, capturedAt time.Time) (FleetInventory, error) {
	items, meta, err := u.Cameras.ListCameras(ctx, rctx, p, 0, status, 0)
	if err != nil {
		return FleetInventory{}, err
	}

	out := make([]FleetInventoryItem, 0, len(items))
	for _, item := range items {
		lastAlert, err := u.findLatestResourceAlert(ctx, rctx, "camera", item.ID)
		if err != nil {
			return FleetInventory{}, err
		}
		out = append(out, buildFleetInventoryCameraItem(item, lastAlert, capturedAt))
	}
	out, err = u.materializeFleetInventorySnapshots(ctx, rctx, out)
	if err != nil {
		return FleetInventory{}, err
	}
	return FleetInventory{Items: out, Meta: meta}, nil
}

func (u Usecase) listFleetInventoryCamerasWithLastAlertFilter(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	p pagination.Pagination,
	statuses []cameraentity.CameraStatus,
	lastAlertFilter fleetInventoryLastAlertFilter,
	capturedAt time.Time,
) (FleetInventory, error) {
	offset := uint64(p.Page-1) * uint64(p.PerPage)
	pageItems := make([]FleetInventoryItem, 0, p.PerPage)
	var total uint64

	for _, status := range statuses {
		page := uint32(1)
		for {
			items, meta, err := u.Cameras.ListCameras(ctx, rctx, pagination.Pagination{
				Page:    page,
				PerPage: 100,
				Query:   p.Query,
			}, 0, status, 0)
			if err != nil {
				return FleetInventory{}, err
			}
			if len(items) == 0 {
				break
			}

			for _, item := range items {
				lastAlert, err := u.findLatestResourceAlert(ctx, rctx, "camera", item.ID)
				if err != nil {
					return FleetInventory{}, err
				}
				if !matchesFleetInventoryLastAlertFilter(lastAlert, lastAlertFilter) {
					continue
				}

				total++
				if total <= offset {
					continue
				}
				if len(pageItems) >= int(p.PerPage) {
					continue
				}
				pageItems = append(pageItems, buildFleetInventoryCameraItem(item, lastAlert, capturedAt))
			}

			if uint64(meta.Page)*uint64(meta.PerPage) >= meta.Total {
				break
			}
			page++
		}
	}

	pageItems, err := u.materializeFleetInventorySnapshots(ctx, rctx, pageItems)
	if err != nil {
		return FleetInventory{}, err
	}
	return FleetInventory{
		Items: pageItems,
		Meta: pagination.Meta{
			Page:    p.Page,
			PerPage: p.PerPage,
			Total:   total,
		},
	}, nil
}

func (u Usecase) listFleetInventoryAttentionCameras(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, capturedAt time.Time) (FleetInventory, error) {
	statuses := []cameraentity.CameraStatus{cameraentity.CameraStatusError, cameraentity.CameraStatusOffline}
	counts := make(map[cameraentity.CameraStatus]uint64, len(statuses))
	var total uint64
	for _, status := range statuses {
		count, err := u.Cameras.CountCameras(ctx, rctx, 0, string(status), nil, p.Query)
		if err != nil {
			return FleetInventory{}, err
		}
		counts[status] = count
		total += count
	}

	items, err := u.listAttentionCamerasPage(ctx, rctx, p, statuses, counts)
	if err != nil {
		return FleetInventory{}, err
	}

	out := make([]FleetInventoryItem, 0, len(items))
	for _, item := range items {
		lastAlert, err := u.findLatestResourceAlert(ctx, rctx, "camera", item.ID)
		if err != nil {
			return FleetInventory{}, err
		}
		out = append(out, buildFleetInventoryCameraItem(item, lastAlert, capturedAt))
	}
	out, err = u.materializeFleetInventorySnapshots(ctx, rctx, out)
	if err != nil {
		return FleetInventory{}, err
	}
	return FleetInventory{
		Items: out,
		Meta: pagination.Meta{
			Page:    p.Page,
			PerPage: p.PerPage,
			Total:   total,
		},
	}, nil
}

func (u Usecase) listAttentionDvrsPage(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	p pagination.Pagination,
	statuses []dvrentity.DvrStatus,
	counts map[dvrentity.DvrStatus]uint64,
) ([]dvrentity.Dvr, error) {
	offset := int((p.Page - 1) * p.PerPage)
	remaining := int(p.PerPage)
	out := make([]dvrentity.Dvr, 0, remaining)

	for _, status := range statuses {
		count := int(counts[status])
		if offset >= count {
			offset -= count
			continue
		}

		take := minInt(remaining, count-offset)
		items, err := u.fetchDvrsByStatusWindow(ctx, rctx, status, p.Query, offset, take)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
		remaining -= len(items)
		if remaining == 0 {
			break
		}
		offset = 0
	}

	return out, nil
}

func (u Usecase) listAttentionCamerasPage(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	p pagination.Pagination,
	statuses []cameraentity.CameraStatus,
	counts map[cameraentity.CameraStatus]uint64,
) ([]cameraentity.Camera, error) {
	offset := int((p.Page - 1) * p.PerPage)
	remaining := int(p.PerPage)
	out := make([]cameraentity.Camera, 0, remaining)

	for _, status := range statuses {
		count := int(counts[status])
		if offset >= count {
			offset -= count
			continue
		}

		take := minInt(remaining, count-offset)
		items, err := u.fetchCamerasByStatusWindow(ctx, rctx, status, p.Query, offset, take)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
		remaining -= len(items)
		if remaining == 0 {
			break
		}
		offset = 0
	}

	return out, nil
}

func (u Usecase) fetchDvrsByStatusWindow(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	status dvrentity.DvrStatus,
	query string,
	offset int,
	limit int,
) ([]dvrentity.Dvr, error) {
	if limit <= 0 {
		return nil, nil
	}

	const pageSize uint32 = 100
	page := uint32(offset/int(pageSize)) + 1
	skip := offset % int(pageSize)
	out := make([]dvrentity.Dvr, 0, limit)

	for len(out) < limit {
		items, meta, err := u.Dvrs.ListDvrs(ctx, rctx, pagination.Pagination{
			Page:    page,
			PerPage: pageSize,
			Query:   query,
		}, status, "")
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			break
		}
		if skip < len(items) {
			chunk := items[skip:]
			need := limit - len(out)
			if len(chunk) > need {
				chunk = chunk[:need]
			}
			out = append(out, chunk...)
		}
		if uint64(meta.Page)*uint64(meta.PerPage) >= meta.Total {
			break
		}
		page++
		skip = 0
	}

	return out, nil
}

func (u Usecase) fetchCamerasByStatusWindow(
	ctx context.Context,
	rctx requestcontext.RequestContext,
	status cameraentity.CameraStatus,
	query string,
	offset int,
	limit int,
) ([]cameraentity.Camera, error) {
	if limit <= 0 {
		return nil, nil
	}

	const pageSize uint32 = 100
	page := uint32(offset/int(pageSize)) + 1
	skip := offset % int(pageSize)
	out := make([]cameraentity.Camera, 0, limit)

	for len(out) < limit {
		items, meta, err := u.Cameras.ListCameras(ctx, rctx, pagination.Pagination{
			Page:    page,
			PerPage: pageSize,
			Query:   query,
		}, 0, status, 0)
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			break
		}
		if skip < len(items) {
			chunk := items[skip:]
			need := limit - len(out)
			if len(chunk) > need {
				chunk = chunk[:need]
			}
			out = append(out, chunk...)
		}
		if uint64(meta.Page)*uint64(meta.PerPage) >= meta.Total {
			break
		}
		page++
		skip = 0
	}

	return out, nil
}

func minInt(left int, right int) int {
	if left < right {
		return left
	}
	return right
}

func resolveFleetInventoryDvrStatuses(value string, attentionOnly bool) ([]dvrentity.DvrStatus, error) {
	if attentionOnly {
		return []dvrentity.DvrStatus{dvrentity.DvrStatusError, dvrentity.DvrStatusOffline}, nil
	}

	status, err := parseFleetInventoryDvrStatus(value)
	if err != nil {
		return nil, err
	}
	return []dvrentity.DvrStatus{status}, nil
}

func resolveFleetInventoryCameraStatuses(value string, attentionOnly bool) ([]cameraentity.CameraStatus, error) {
	if attentionOnly {
		return []cameraentity.CameraStatus{cameraentity.CameraStatusError, cameraentity.CameraStatusOffline}, nil
	}

	status, err := parseFleetInventoryCameraStatus(value)
	if err != nil {
		return nil, err
	}
	return []cameraentity.CameraStatus{status}, nil
}

func normalizeFleetInventoryDeviceType(value FleetInventoryDeviceType) FleetInventoryDeviceType {
	switch FleetInventoryDeviceType(strings.ToLower(strings.TrimSpace(string(value)))) {
	case FleetInventoryDeviceTypeDvr:
		return FleetInventoryDeviceTypeDvr
	case FleetInventoryDeviceTypeCamera:
		return FleetInventoryDeviceTypeCamera
	default:
		return ""
	}
}

func parseFleetInventoryDvrStatus(value string) (dvrentity.DvrStatus, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", string(dvrentity.DvrStatusUnspecified):
		return dvrentity.DvrStatusUnspecified, nil
	case string(dvrentity.DvrStatusActive):
		return dvrentity.DvrStatusActive, nil
	case string(dvrentity.DvrStatusInactive):
		return dvrentity.DvrStatusInactive, nil
	case string(dvrentity.DvrStatusError):
		return dvrentity.DvrStatusError, nil
	case string(dvrentity.DvrStatusOffline):
		return dvrentity.DvrStatusOffline, nil
	default:
		return "", interfaces.ErrInvalidArgument
	}
}

func parseFleetInventoryCameraStatus(value string) (cameraentity.CameraStatus, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", string(cameraentity.CameraStatusUnspecified):
		return cameraentity.CameraStatusUnspecified, nil
	case string(cameraentity.CameraStatusActive):
		return cameraentity.CameraStatusActive, nil
	case string(cameraentity.CameraStatusInactive):
		return cameraentity.CameraStatusInactive, nil
	case string(cameraentity.CameraStatusError):
		return cameraentity.CameraStatusError, nil
	case string(cameraentity.CameraStatusOffline):
		return cameraentity.CameraStatusOffline, nil
	default:
		return "", interfaces.ErrInvalidArgument
	}
}

func parseFleetInventoryAlertSeverity(value string) (*alertentity.Severity, error) {
	switch normalized := strings.ToLower(strings.TrimSpace(value)); normalized {
	case "":
		return nil, nil
	case string(alertentity.SeverityLow):
		value := alertentity.SeverityLow
		return &value, nil
	case string(alertentity.SeverityMedium):
		value := alertentity.SeverityMedium
		return &value, nil
	case string(alertentity.SeverityHigh):
		value := alertentity.SeverityHigh
		return &value, nil
	case string(alertentity.SeverityCritical):
		value := alertentity.SeverityCritical
		return &value, nil
	default:
		return nil, interfaces.ErrInvalidArgument
	}
}

func parseFleetInventoryAlertState(value string) (*fleetInventoryAlertState, error) {
	switch normalized := strings.ToLower(strings.TrimSpace(value)); normalized {
	case "":
		return nil, nil
	case string(fleetInventoryAlertStateOpen):
		state := fleetInventoryAlertStateOpen
		return &state, nil
	case string(fleetInventoryAlertStateAcknowledged):
		state := fleetInventoryAlertStateAcknowledged
		return &state, nil
	case string(fleetInventoryAlertStateResolved):
		state := fleetInventoryAlertStateResolved
		return &state, nil
	default:
		return nil, interfaces.ErrInvalidArgument
	}
}

func matchesFleetInventoryLastAlertFilter(lastAlert *alertentity.Alert, filter fleetInventoryLastAlertFilter) bool {
	if filter.WithAlert && lastAlert == nil {
		return false
	}
	if filter.Severity != nil {
		if lastAlert == nil {
			return false
		}
		if lastAlert.Severity != *filter.Severity {
			return false
		}
	}
	if filter.State != nil {
		if lastAlert == nil {
			return false
		}
		if classifyFleetInventoryAlertState(lastAlert) != *filter.State {
			return false
		}
	}
	return true
}

func classifyFleetInventoryAlertState(lastAlert *alertentity.Alert) fleetInventoryAlertState {
	if lastAlert == nil {
		return fleetInventoryAlertStateOpen
	}
	if lastAlert.Resolved {
		return fleetInventoryAlertStateResolved
	}
	if lastAlert.Acknowledged {
		return fleetInventoryAlertStateAcknowledged
	}
	return fleetInventoryAlertStateOpen
}

func buildFleetInventoryDvrItem(item dvrentity.Dvr, lastAlert *alertentity.Alert, capturedAt time.Time) FleetInventoryItem {
	return FleetInventoryItem{
		ID:           item.ID,
		DeviceType:   FleetInventoryDeviceTypeDvr,
		Name:         item.Name,
		Status:       string(item.Status),
		Manufacturer: optionalTrimmedString(item.Manufacturer),
		Model:        optionalTrimmedString(item.Model),
		SerialNumber: optionalTrimmedString(item.SerialNumber),
		UpdatedAt:    item.UpdatedAt.UTC(),
		LastAlert:    lastAlert,
		LatestSnapshot: &devicehealthsnapshotentity.Snapshot{
			ResourceType:    string(FleetInventoryDeviceTypeDvr),
			ResourceID:      item.ID,
			Name:            item.Name,
			Status:          string(item.Status),
			Source:          devicehealthsnapshotentity.SourceCatalog,
			Manufacturer:    optionalTrimmedString(item.Manufacturer),
			Model:           optionalTrimmedString(item.Model),
			SerialNumber:    optionalTrimmedString(item.SerialNumber),
			FirmwareVersion: optionalTrimmedString(item.FirmwareVersion),
			CapturedAt:      capturedAt.UTC(),
		},
	}
}

func buildFleetInventoryCameraItem(item cameraentity.Camera, lastAlert *alertentity.Alert, capturedAt time.Time) FleetInventoryItem {
	dvrID := item.DvrID
	channel := item.Channel
	recordingEnabled := item.RecordingEnabled
	streamingEnabled := item.StreamingEnabled
	continuousStreamEnabled := item.ContinuousStreamEnabled
	return FleetInventoryItem{
		ID:         item.ID,
		DeviceType: FleetInventoryDeviceTypeCamera,
		Name:       item.Name,
		Status:     string(item.Status),
		DvrID:      &dvrID,
		Channel:    &channel,
		Model:      optionalTrimmedString(item.Model),
		UpdatedAt:  item.UpdatedAt.UTC(),
		LastAlert:  lastAlert,
		LatestSnapshot: &devicehealthsnapshotentity.Snapshot{
			ResourceType:            string(FleetInventoryDeviceTypeCamera),
			ResourceID:              item.ID,
			Name:                    item.Name,
			Status:                  string(item.Status),
			Source:                  devicehealthsnapshotentity.SourceCatalog,
			Model:                   optionalTrimmedString(item.Model),
			DvrID:                   &dvrID,
			Channel:                 &channel,
			RecordingEnabled:        &recordingEnabled,
			StreamingEnabled:        &streamingEnabled,
			ContinuousStreamEnabled: &continuousStreamEnabled,
			CapturedAt:              capturedAt.UTC(),
		},
	}
}

func (u Usecase) materializeFleetInventorySnapshots(ctx context.Context, rctx requestcontext.RequestContext, items []FleetInventoryItem) ([]FleetInventoryItem, error) {
	if len(items) == 0 || u.DeviceHealthSnapshots == nil {
		return items, nil
	}

	refs := make([]devicehealthsnapshotentity.Ref, 0, len(items))
	for _, item := range items {
		if item.LatestSnapshot == nil {
			continue
		}
		snapshot := item.LatestSnapshot.Normalize()
		if !snapshot.IsValid() {
			continue
		}
		refs = append(refs, devicehealthsnapshotentity.Ref{
			ResourceType: snapshot.ResourceType,
			ResourceID:   snapshot.ResourceID,
		})
	}
	if len(refs) == 0 {
		return items, nil
	}

	stored, err := u.DeviceHealthSnapshots.GetDeviceHealthSnapshots(ctx, rctx, refs)
	if err != nil {
		return nil, err
	}
	byKey := make(map[string]devicehealthsnapshotentity.Snapshot, len(stored))
	for _, item := range stored {
		byKey[fleetInventorySnapshotKey(item.ResourceType, item.ResourceID)] = item
	}
	for index := range items {
		if items[index].LatestSnapshot == nil {
			continue
		}
		key := fleetInventorySnapshotKey(items[index].LatestSnapshot.ResourceType, items[index].LatestSnapshot.ResourceID)
		if storedSnapshot, ok := byKey[key]; ok {
			snapshot := storedSnapshot
			items[index].LatestSnapshot = &snapshot
		}
	}
	return items, nil
}

func fleetInventorySnapshotKey(resourceType string, resourceID uint64) string {
	return strings.TrimSpace(resourceType) + ":" + strconv.FormatUint(resourceID, 10)
}

func optionalTrimmedString(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func uint64PtrToCSV(value *uint64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatUint(*value, 10)
}

func uint32PtrToCSV(value *uint32) string {
	if value == nil {
		return ""
	}
	return strconv.FormatUint(uint64(*value), 10)
}

func fleetString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func formatCSVTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
