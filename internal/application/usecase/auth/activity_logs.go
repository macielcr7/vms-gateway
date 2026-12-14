package auth

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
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

// WriteActivityLogsCSV writes the export from the start of output and returns its length.
func (u Usecase) WriteActivityLogsCSV(ctx context.Context, rctx requestcontext.RequestContext, filter activitylogrepo.ListFilter, output io.WriteSeeker) (int64, error) {
	if u.ActivityLogs == nil {
		return 0, interfaces.ErrUnavailable
	}
	if _, err := output.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}

	filter.Action = strings.TrimSpace(filter.Action)
	if pager, ok := u.ActivityLogs.(activitylogrepo.PageRepository); ok {
		err := writeActivityLogCursorCSV(ctx, rctx, filter, output, pager)
		if err == nil {
			return output.Seek(0, io.SeekCurrent)
		}
		if !errors.Is(err, interfaces.ErrNotImplemented) {
			return 0, err
		}
		// A rolling upgrade can route different pages to different Database versions.
		if _, err := output.Seek(0, io.SeekStart); err != nil {
			return 0, err
		}
	}

	p := pagination.Pagination{Page: 1, PerPage: activityLogsExportPageSize}
	var fetched uint64
	err := writeActivityLogCSV(ctx, output, func() ([]activitylogrepo.ActivityLog, bool, error) {
		items, meta, err := u.ListActivityLogs(ctx, rctx, filter, p)
		fetched += uint64(len(items))
		p.Page++
		return items, len(items) > 0 && fetched < meta.Total, err
	})
	if err != nil {
		return 0, err
	}
	return output.Seek(0, io.SeekCurrent)
}

func writeActivityLogCursorCSV(ctx context.Context, rctx requestcontext.RequestContext, filter activitylogrepo.ListFilter, output io.Writer, pager activitylogrepo.PageRepository) error {
	var before *activitylogrepo.Cursor
	return writeActivityLogCSV(ctx, output, func() ([]activitylogrepo.ActivityLog, bool, error) {
		items, next, err := pager.ListPage(ctx, rctx, filter, before)
		if err != nil {
			return nil, false, err
		}
		if next != nil && (len(items) == 0 || (before != nil && !activityLogCursorPrecedes(next, before))) {
			return nil, false, errors.New("activity log cursor did not advance")
		}
		before = next
		return items, next != nil, nil
	})
}

func activityLogCursorPrecedes(cursor, before *activitylogrepo.Cursor) bool {
	return cursor.CreatedAt.Before(before.CreatedAt) || (cursor.CreatedAt.Equal(before.CreatedAt) && cursor.LogID < before.LogID)
}

func writeActivityLogCSV(ctx context.Context, output io.Writer, load func() ([]activitylogrepo.ActivityLog, bool, error)) error {
	writer := csv.NewWriter(output)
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
		return err
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		items, more, err := load()
		if err != nil {
			return err
		}
		for _, item := range items {
			if err := writer.Write([]string{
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
			}); err != nil {
				return err
			}
		}
		if !more {
			break
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return err
	}
	return ctx.Err()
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
