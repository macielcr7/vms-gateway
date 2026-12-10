package system

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
)

type alertRepoSpy struct {
	input alertrepo.UpsertInput
}

func (s *alertRepoSpy) UpsertAlert(_ context.Context, _ requestcontext.RequestContext, input alertrepo.UpsertInput) (alertentity.Alert, bool, error) {
	s.input = input
	return alertentity.Alert{ID: 1, AlertType: input.AlertType}, false, nil
}

func (s *alertRepoSpy) ListAlerts(context.Context, requestcontext.RequestContext, alertrepo.ListFilter) ([]alertentity.Alert, error) {
	panic("not used")
}

func (s *alertRepoSpy) AcknowledgeAlert(context.Context, requestcontext.RequestContext, uint64, *uint64) (alertentity.Alert, bool, error) {
	panic("not used")
}

func (s *alertRepoSpy) ResolveAlert(context.Context, requestcontext.RequestContext, uint64) (alertentity.Alert, bool, error) {
	panic("not used")
}

func TestUpsertAlert_UnavailableWithoutRepository(t *testing.T) {
	_, _, err := (Usecase{}).UpsertAlert(context.Background(), requestcontext.RequestContext{}, UpsertAlertInput{})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestUpsertAlert_TrimsAndValidatesInput(t *testing.T) {
	resourceType := " recording "
	resourceID := uint64(15)
	repo := &alertRepoSpy{}

	alert, _, err := (Usecase{Alerts: repo}).UpsertAlert(context.Background(), requestcontext.RequestContext{}, UpsertAlertInput{
		AlertType:    " CONVERSION_FAILED ",
		Severity:     alertentity.SeverityHigh,
		Title:        " Conversão falhou ",
		Message:      " ffmpeg failed ",
		Source:       " vms-convert ",
		ResourceType: &resourceType,
		ResourceID:   &resourceID,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if alert.ID != 1 {
		t.Fatalf("alert=%+v", alert)
	}
	if repo.input.AlertType != "CONVERSION_FAILED" || repo.input.Title != "Conversão falhou" || repo.input.Message != "ffmpeg failed" || repo.input.Source != "vms-convert" {
		t.Fatalf("input=%+v", repo.input)
	}
	if repo.input.ResourceType == nil || *repo.input.ResourceType != "recording" || *repo.input.ResourceID != 15 {
		t.Fatalf("input=%+v", repo.input)
	}
}

func TestUpsertAlert_RejectsPartialResourceReference(t *testing.T) {
	resourceType := "recording"
	_, _, err := (Usecase{Alerts: &alertRepoSpy{}}).UpsertAlert(context.Background(), requestcontext.RequestContext{}, UpsertAlertInput{
		AlertType:    "CONVERSION_FAILED",
		Severity:     alertentity.SeverityHigh,
		Title:        "Conversão falhou",
		Message:      "ffmpeg failed",
		Source:       "vms-convert",
		ResourceType: &resourceType,
	})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}
