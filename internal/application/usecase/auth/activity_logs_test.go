package auth

import (
	"context"
	"strings"
	"testing"
	"time"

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

func TestExportActivityLogsCSV_PaginatesAndSerializes(t *testing.T) {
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

	payload, err := uc.ExportActivityLogsCSV(context.Background(), requestcontext.RequestContext{}, activitylogrepo.ListFilter{
		UserID: 7,
		Action: " auth.login.success ",
	})
	if err != nil {
		t.Fatalf("ExportActivityLogsCSV() error = %v", err)
	}

	output := string(payload)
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
