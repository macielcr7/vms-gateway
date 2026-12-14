package auth

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type exportActivityLogsRepo struct {
	listFn func(ctx context.Context, rctx requestcontext.RequestContext, filter activitylogrepo.ListFilter, p pagination.Pagination) ([]activitylogrepo.ActivityLog, pagination.Meta, error)
}

func (f exportActivityLogsRepo) Create(context.Context, requestcontext.RequestContext, activitylogrepo.CreateInput) (uint64, error) {
	return 1, nil
}

func (f exportActivityLogsRepo) List(ctx context.Context, rctx requestcontext.RequestContext, filter activitylogrepo.ListFilter, p pagination.Pagination) ([]activitylogrepo.ActivityLog, pagination.Meta, error) {
	if f.listFn != nil {
		return f.listFn(ctx, rctx, filter, p)
	}
	return nil, pagination.Meta{}, nil
}

func TestListActivityLogs_UnavailableWhenNilRepo(t *testing.T) {
	uc := Usecase{}
	_, _, err := uc.ListActivityLogs(context.Background(), requestcontext.RequestContext{}, activitylogrepo.ListFilter{}, pagination.Pagination{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestWriteActivityLogsCSV_LegacyPaginatesAndSerializes(t *testing.T) {
	now := time.Date(2026, 4, 2, 12, 0, 0, 0, time.UTC)
	uc := Usecase{
		ActivityLogs: exportActivityLogsRepo{
			listFn: func(_ context.Context, _ requestcontext.RequestContext, filter activitylogrepo.ListFilter, p pagination.Pagination) ([]activitylogrepo.ActivityLog, pagination.Meta, error) {
				if filter.UserID != 7 || filter.Action != "auth.login.success" {
					t.Fatalf("unexpected filter: %#v", filter)
				}

				switch p.Page {
				case 1:
					return []activitylogrepo.ActivityLog{
						{
							ID:           1,
							UserID:       7,
							Action:       "auth.login.success",
							ResourceType: "auth_session",
							ResourceID:   11,
							DetailsJSON:  "{\"ip\":\"1.1.1.1\"}",
							IPAddress:    "1.1.1.1",
							UserAgent:    "Chrome",
							SessionID:    "sess-1",
							CreatedAt:    now,
						},
					}, pagination.Meta{Page: 1, PerPage: p.PerPage, Total: 2}, nil
				case 2:
					return []activitylogrepo.ActivityLog{
						{
							ID:           2,
							UserID:       7,
							Action:       "auth.login.success",
							ResourceType: "auth_session",
							ResourceID:   12,
							DetailsJSON:  "{\"ip\":\"2.2.2.2\"}",
							IPAddress:    "2.2.2.2",
							UserAgent:    "Firefox",
							SessionID:    "sess-2",
							CreatedAt:    now.Add(time.Minute),
						},
					}, pagination.Meta{Page: 2, PerPage: p.PerPage, Total: 2}, nil
				default:
					return nil, pagination.Meta{Page: p.Page, PerPage: p.PerPage, Total: 2}, nil
				}
			},
		},
	}

	output := readActivityLogsCSV(t, t.Context(), uc, activitylogrepo.ListFilter{
		UserID: 7,
		Action: " auth.login.success ",
	})

	if !strings.Contains(output, "log_id,user_id,action,resource_type,resource_id,session_id,ip_address,user_agent,details_json,created_at") {
		t.Fatalf("expected CSV header, got %q", output)
	}
	if !strings.Contains(output, "1,7,auth.login.success,auth_session,11,sess-1,1.1.1.1,Chrome,\"{\"\"ip\"\":\"\"1.1.1.1\"\"}\",2026-04-02T12:00:00Z") {
		t.Fatalf("expected first row in CSV, got %q", output)
	}
	if !strings.Contains(output, "2,7,auth.login.success,auth_session,12,sess-2,2.2.2.2,Firefox,\"{\"\"ip\"\":\"\"2.2.2.2\"\"}\",2026-04-02T12:01:00Z") {
		t.Fatalf("expected second row in CSV, got %q", output)
	}
}

type activityLogPager struct {
	exportActivityLogsRepo
	listPageFn func(context.Context, activitylogrepo.ListFilter, *activitylogrepo.Cursor) ([]activitylogrepo.ActivityLog, *activitylogrepo.Cursor, error)
}

func (p activityLogPager) ListPage(ctx context.Context, _ requestcontext.RequestContext, filter activitylogrepo.ListFilter, before *activitylogrepo.Cursor) ([]activitylogrepo.ActivityLog, *activitylogrepo.Cursor, error) {
	return p.listPageFn(ctx, filter, before)
}

func TestWriteActivityLogsCSV_CursorMatchesLegacy(t *testing.T) {
	now := time.Date(2026, 4, 2, 12, 0, 0, 0, time.UTC)
	logs := []activitylogrepo.ActivityLog{
		{ID: 13, UserID: 7, Action: "auth.login.success", CreatedAt: now, DetailsJSON: "{\"message\":\"a,b\"}"},
		{ID: 12, UserID: 7, Action: "auth.login.success", CreatedAt: now},
		{ID: 11, UserID: 7, Action: "auth.login.success", CreatedAt: now.Add(-time.Second)},
	}
	legacy := exportActivityLogsRepo{
		listFn: func(_ context.Context, _ requestcontext.RequestContext, f activitylogrepo.ListFilter, p pagination.Pagination) ([]activitylogrepo.ActivityLog, pagination.Meta, error) {
			if f.UserID != 7 || f.Action != "auth.login.success" || p.Page != 1 {
				t.Fatalf("unexpected legacy request: filter=%+v page=%d", f, p.Page)
			}
			return logs, pagination.Meta{Total: uint64(len(logs))}, nil
		},
	}
	filter := activitylogrepo.ListFilter{UserID: 7, Action: " auth.login.success "}
	want := readActivityLogsCSV(t, t.Context(), Usecase{ActivityLogs: legacy}, filter)

	for _, mixed := range []bool{false, true} {
		pager := activityLogPager{
			exportActivityLogsRepo: legacy,
			listPageFn: func(_ context.Context, f activitylogrepo.ListFilter, before *activitylogrepo.Cursor) ([]activitylogrepo.ActivityLog, *activitylogrepo.Cursor, error) {
				if f.UserID != 7 || f.Action != "auth.login.success" {
					t.Fatalf("unexpected cursor filter %+v", f)
				}
				if before == nil {
					first := logs[0]
					if mixed {
						first.DetailsJSON = strings.Repeat("discard this partial response", 900)
					}
					return []activitylogrepo.ActivityLog{first}, &activitylogrepo.Cursor{CreatedAt: now, LogID: 13}, nil
				}
				if before.LogID != 13 || !before.CreatedAt.Equal(now) {
					t.Fatalf("unexpected cursor %+v", before)
				}
				if mixed {
					return nil, nil, interfaces.ErrNotImplemented
				}
				return logs[1:], nil, nil
			},
		}
		if got := readActivityLogsCSV(t, t.Context(), Usecase{ActivityLogs: pager}, filter); got != want {
			t.Fatalf("mixed=%v; CSV = %q, want %q", mixed, got, want)
		}
	}
}

func TestWriteActivityLogsCSV_DoesNotFallbackOnCancellationOrRPCFailure(t *testing.T) {
	for _, unavailable := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		calls := 0
		uc := Usecase{ActivityLogs: activityLogPager{
			exportActivityLogsRepo: exportActivityLogsRepo{
				listFn: func(context.Context, requestcontext.RequestContext, activitylogrepo.ListFilter, pagination.Pagination) ([]activitylogrepo.ActivityLog, pagination.Meta, error) {
					t.Fatal("unexpected fallback")
					return nil, pagination.Meta{}, nil
				},
			},
			listPageFn: func(context.Context, activitylogrepo.ListFilter, *activitylogrepo.Cursor) ([]activitylogrepo.ActivityLog, *activitylogrepo.Cursor, error) {
				calls++
				if unavailable {
					return nil, nil, interfaces.ErrUnavailable
				}
				cancel()
				return []activitylogrepo.ActivityLog{{ID: 1}}, &activitylogrepo.Cursor{LogID: 1}, nil
			},
		}}
		got, err := uc.WriteActivityLogsCSV(ctx, requestcontext.RequestContext{}, activitylogrepo.ListFilter{}, newActivityLogCSVFile(t))
		want := context.Canceled
		if unavailable {
			want = interfaces.ErrUnavailable
		}
		if got != 0 || !errors.Is(err, want) || calls != 1 {
			t.Fatalf("size=%d, err=%v, calls=%d; want size=0, err=%v, calls=1", got, err, calls, want)
		}
	}
}

func newActivityLogCSVFile(t *testing.T) *os.File {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "activity-*.csv")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return file
}

func readActivityLogsCSV(t *testing.T, ctx context.Context, uc Usecase, filter activitylogrepo.ListFilter) string {
	t.Helper()
	file := newActivityLogCSVFile(t)
	size, err := uc.WriteActivityLogsCSV(ctx, requestcontext.RequestContext{}, filter, file)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := io.ReadAll(io.NewSectionReader(file, 0, size))
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}
