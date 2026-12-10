package auth

import (
	"bytes"
	"context"
	"encoding/csv"
	"strconv"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

const activityLogsExportPageSize uint32 = 500

func (u Usecase) ListActivityLogs(ctx context.Context, rctx requestcontext.RequestContext, filter activitylogrepo.ListFilter, p pagination.Pagination) ([]activitylogrepo.ActivityLog, pagination.Meta, error) {
	if u.ActivityLogs == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}

	if p.Page == 0 {
		p.Page = 1
	}
	if p.PerPage == 0 {
		p.PerPage = 50
	}
	if p.PerPage > 500 {
		return nil, pagination.Meta{}, interfaces.ErrInvalidArgument
	}

	filter.Action = strings.TrimSpace(filter.Action)
	return u.ActivityLogs.List(ctx, rctx, filter, p)
}

func (u Usecase) ExportActivityLogsCSV(ctx context.Context, rctx requestcontext.RequestContext, filter activitylogrepo.ListFilter) ([]byte, error) {
	if u.ActivityLogs == nil {
		return nil, interfaces.ErrUnavailable
	}

	filter.Action = strings.TrimSpace(filter.Action)

	p := pagination.Pagination{
		Page:    1,
		PerPage: activityLogsExportPageSize,
	}
	items := make([]activitylogrepo.ActivityLog, 0, activityLogsExportPageSize)

	for {
		pageItems, meta, err := u.ListActivityLogs(ctx, rctx, filter, p)
		if err != nil {
			return nil, err
		}

		items = append(items, pageItems...)
		if len(pageItems) == 0 || len(items) >= int(meta.Total) {
			break
		}

		p.Page++
	}

	buffer := &bytes.Buffer{}
	writer := csv.NewWriter(buffer)
	if err := writer.Write([]string{
		"log_id",
		"user_id",
		"action",
		"resource_type",
		"resource_id",
		"session_id",
		"ip_address",
		"user_agent",
		"details_json",
		"created_at",
	}); err != nil {
		return nil, err
	}

	for _, item := range items {
		record := []string{
			strconv.FormatUint(item.ID, 10),
			authUint64ToCSV(item.UserID),
			item.Action,
			item.ResourceType,
			authUint64ToCSV(item.ResourceID),
			item.SessionID,
			item.IPAddress,
			item.UserAgent,
			item.DetailsJSON,
			formatAuthCSVTime(item.CreatedAt),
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

func authUint64ToCSV(value uint64) string {
	if value == 0 {
		return ""
	}
	return strconv.FormatUint(value, 10)
}

func formatAuthCSVTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
