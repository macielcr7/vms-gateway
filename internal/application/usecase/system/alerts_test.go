package system

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
)

type fakeAlertRepo struct {
	lastAckBy  *uint64
	lastUpsert alertrepo.UpsertInput
	lastList   alertrepo.ListFilter
	listFn     func(context.Context, requestcontext.RequestContext, alertrepo.ListFilter) ([]alertentity.Alert, error)
}

func (f *fakeAlertRepo) UpsertAlert(_ context.Context, _ requestcontext.RequestContext, input alertrepo.UpsertInput) (alertentity.Alert, bool, error) {
	f.lastUpsert = input
	return alertentity.Alert{ID: 1}, true, nil
}

func (f *fakeAlertRepo) ListAlerts(ctx context.Context, rctx requestcontext.RequestContext, filter alertrepo.ListFilter) ([]alertentity.Alert, error) {
	f.lastList = filter
	if f.listFn != nil {
		return f.listFn(ctx, rctx, filter)
	}
	return nil, nil
}

func (f *fakeAlertRepo) AcknowledgeAlert(_ context.Context, _ requestcontext.RequestContext, _ uint64, acknowledgedBy *uint64) (alertentity.Alert, bool, error) {
	f.lastAckBy = acknowledgedBy
	return alertentity.Alert{ID: 1}, true, nil
}

func (f *fakeAlertRepo) ResolveAlert(context.Context, requestcontext.RequestContext, uint64) (alertentity.Alert, bool, error) {
	return alertentity.Alert{ID: 1}, true, nil
}

func TestAlerts_ListAlerts_UnavailableWhenNilRepo(t *testing.T) {
	uc := Usecase{}
	_, err := uc.ListAlerts(context.Background(), requestcontext.RequestContext{}, alertrepo.ListFilter{})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestAlerts_ListAlerts_RejectsPartialResourceFilter(t *testing.T) {
	uc := Usecase{Alerts: &fakeAlertRepo{}}
	resourceType := "camera"
	_, err := uc.ListAlerts(context.Background(), requestcontext.RequestContext{}, alertrepo.ListFilter{
		ResourceType: &resourceType,
	})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestAlerts_ListAlerts_NormalizesExtendedFilters(t *testing.T) {
	repo := &fakeAlertRepo{}
	uc := Usecase{Alerts: repo}
	severity := alertentity.SeverityCritical
	source := " vms-engine "
	alertType := " CAMERA_OFFLINE "

	_, err := uc.ListAlerts(context.Background(), requestcontext.RequestContext{}, alertrepo.ListFilter{
		Severity:  &severity,
		Source:    &source,
		AlertType: &alertType,
		Limit:     10,
	})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if repo.lastList.Severity == nil || *repo.lastList.Severity != alertentity.SeverityCritical {
		t.Fatalf("severity=%v", repo.lastList.Severity)
	}
	if repo.lastList.Source == nil || *repo.lastList.Source != "vms-engine" {
		t.Fatalf("source=%v", repo.lastList.Source)
	}
	if repo.lastList.AlertType == nil || *repo.lastList.AlertType != "CAMERA_OFFLINE" {
		t.Fatalf("alert_type=%v", repo.lastList.AlertType)
	}
}

func TestAlerts_AcknowledgeAlert_UsesAuthenticatedUser(t *testing.T) {
	repo := &fakeAlertRepo{}
	uc := Usecase{Alerts: repo}

	_, updated, err := uc.AcknowledgeAlert(context.Background(), requestcontext.RequestContext{UserID: 42}, 10)
	if err != nil {
		t.Fatalf("AcknowledgeAlert returned error: %v", err)
	}
	if !updated {
		t.Fatalf("expected updated=true")
	}
	if repo.lastAckBy == nil || *repo.lastAckBy != 42 {
		t.Fatalf("expected acknowledged_by=42, got %v", repo.lastAckBy)
	}
}

func TestAlerts_UpsertAlert_RejectsInvalidSeverity(t *testing.T) {
	uc := Usecase{Alerts: &fakeAlertRepo{}}

	_, _, err := uc.UpsertAlert(context.Background(), requestcontext.RequestContext{}, alertrepo.UpsertInput{
		AlertType: "DVR_OFFLINE",
		Severity:  "invalid",
		Title:     "DVR offline",
		Message:   "dvr is offline",
		Source:    "vms-gateway",
	})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestAlerts_UpsertAlert_NormalizesAndDelegates(t *testing.T) {
	repo := &fakeAlertRepo{}
	uc := Usecase{Alerts: repo}
	resourceType := " dvr "
	resourceID := uint64(7)

	_, deduplicated, err := uc.UpsertAlert(context.Background(), requestcontext.RequestContext{}, alertrepo.UpsertInput{
		AlertType:    " DVR_OFFLINE ",
		Severity:     alertentity.SeverityHigh,
		Title:        " DVR offline ",
		Message:      " dvr is offline ",
		Source:       " vms-gateway ",
		ResourceType: &resourceType,
		ResourceID:   &resourceID,
	})
	if err != nil {
		t.Fatalf("UpsertAlert returned error: %v", err)
	}
	if !deduplicated {
		t.Fatalf("expected deduplicated=true")
	}
	if repo.lastUpsert.AlertType != "DVR_OFFLINE" {
		t.Fatalf("alert_type=%q", repo.lastUpsert.AlertType)
	}
	if repo.lastUpsert.Title != "DVR offline" {
		t.Fatalf("title=%q", repo.lastUpsert.Title)
	}
	if repo.lastUpsert.Message != "dvr is offline" {
		t.Fatalf("message=%q", repo.lastUpsert.Message)
	}
	if repo.lastUpsert.Source != "vms-gateway" {
		t.Fatalf("source=%q", repo.lastUpsert.Source)
	}
	if repo.lastUpsert.ResourceType == nil || *repo.lastUpsert.ResourceType != "dvr" {
		t.Fatalf("resource_type=%v", repo.lastUpsert.ResourceType)
	}
}
