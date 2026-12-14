package system

import (
	"bytes"
	"context"
	"encoding/csv"
	"strconv"
	"strings"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	devicehealthevententity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/device_health_event"
	devicehealtheventrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/device_health_event"
)

const deviceHealthEventsExportPageSize uint32 = 500

func (u Usecase) ListDeviceHealthEvents(ctx context.Context, rctx requestcontext.RequestContext, filter devicehealtheventrepo.ListFilter) (devicehealtheventrepo.Page, error) {
	if u.DeviceHealthEvents == nil {
		return devicehealtheventrepo.Page{}, interfaces.ErrUnavailable
	}

	filter = filter.Normalize()
	if filter.ResourceType == "" || filter.ResourceID == 0 {
		return devicehealtheventrepo.Page{}, interfaces.ErrInvalidArgument
	}
	if filter.Severity != nil && !filter.Severity.IsValid() {
		return devicehealtheventrepo.Page{}, interfaces.ErrInvalidArgument
	}
	if filter.State != nil && !filter.State.IsValid() {
		return devicehealtheventrepo.Page{}, interfaces.ErrInvalidArgument
	}
	if filter.EventType != nil && !filter.EventType.IsValid() {
		return devicehealtheventrepo.Page{}, interfaces.ErrInvalidArgument
	}
	if filter.StartAt != nil && filter.EndAt != nil && filter.EndAt.Before(*filter.StartAt) {
		return devicehealtheventrepo.Page{}, interfaces.ErrInvalidArgument
	}
	switch {
	case filter.Limit == 0:
		filter.Limit = defaultListLimit
	case filter.Limit > maxListLimit:
		return devicehealtheventrepo.Page{}, interfaces.ErrInvalidArgument
	}
	if strings.TrimSpace(filter.ResourceType) == "" {
		return devicehealtheventrepo.Page{}, interfaces.ErrInvalidArgument
	}

	return u.DeviceHealthEvents.ListDeviceHealthEvents(ctx, rctx, filter)
}

func (u Usecase) ExportDeviceHealthEventsCSV(ctx context.Context, rctx requestcontext.RequestContext, filter devicehealtheventrepo.ListFilter) ([]byte, error) {
	if u.DeviceHealthEvents == nil {
		return nil, interfaces.ErrUnavailable
	}

	filter = filter.Normalize()
	filter.Limit = deviceHealthEventsExportPageSize
	filter.Offset = 0

	items := make([]devicehealthevententity.Event, 0, deviceHealthEventsExportPageSize)
	for {
		page, err := u.ListDeviceHealthEvents(ctx, rctx, filter)
		if err != nil {
			return nil, err
		}
		items = append(items, page.Items...)
		if len(page.Items) < int(deviceHealthEventsExportPageSize) {
			break
		}
		filter.Offset += uint32(len(page.Items))
	}

	buffer := &bytes.Buffer{}
	writer := csv.NewWriter(buffer)
	if err := writer.Write([]string{
		"event_id",
		"alert_id",
		"resource_type",
		"resource_id",
		"event_type",
		"state",
		"severity",
		"alert_type",
		"title",
		"message",
		"source",
		"acknowledged_by",
		"alert_acknowledged",
		"alert_resolved",
		"occurred_at",
	}); err != nil {
		return nil, err
	}

	for _, item := range items {
		record := []string{
			strconv.FormatUint(item.ID, 10),
			strconv.FormatUint(item.AlertID, 10),
			item.ResourceType,
			strconv.FormatUint(item.ResourceID, 10),
			string(item.EventType),
			string(item.State),
			string(item.Severity),
			item.AlertType,
			item.Title,
			item.Message,
			item.Source,
			uint64PtrToCSV(item.AcknowledgedBy),
			strconv.FormatBool(item.AlertAcknowledged),
			strconv.FormatBool(item.AlertResolved),
			formatCSVTime(item.OccurredAt),
		}
		if err := writer.Write(record); err != nil {
			return nil, err
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
