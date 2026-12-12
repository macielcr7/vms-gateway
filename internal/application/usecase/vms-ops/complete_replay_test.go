package vmsops

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
	replaysessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	alertrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/system/alert"
	replaysessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
)

type replayStatusRepoSpy struct {
	replaySessionID uint64
	status          string
	sourceFrameRate string
	calls           int
	session         replaysessionentity.ReplaySession
}

func (s *replayStatusRepoSpy) CreateReplaySession(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, time.Time, time.Time, string) (replaysessionentity.ReplaySession, error) {
	panic("not used")
}

func (s *replayStatusRepoSpy) ListReplaySessions(context.Context, requestcontext.RequestContext, pagination.Pagination, replaysessionrepo.ListFilter) ([]replaysessionentity.ReplaySession, pagination.Meta, error) {
	panic("not used")
}

func (s *replayStatusRepoSpy) GetReplaySession(context.Context, requestcontext.RequestContext, uint64) (replaysessionentity.ReplaySession, error) {
	return s.session, nil
}

func (s *replayStatusRepoSpy) UpdateReplaySessionStatus(_ context.Context, _ requestcontext.RequestContext, replaySessionID uint64, status, _, sourceFrameRate string) error {
	s.calls++
	s.replaySessionID = replaySessionID
	s.status = status
	s.sourceFrameRate = sourceFrameRate
	return nil
}

func (s *replayStatusRepoSpy) ResetReplaySessionForRecover(context.Context, requestcontext.RequestContext, uint64) error {
	panic("not used")
}

type completeReplayAlertRepoSpy struct {
	inputs []alertrepo.UpsertInput
}

func (s *completeReplayAlertRepoSpy) UpsertAlert(_ context.Context, _ requestcontext.RequestContext, input alertrepo.UpsertInput) (alertentity.Alert, bool, error) {
	s.inputs = append(s.inputs, input)
	return alertentity.Alert{ID: uint64(len(s.inputs))}, false, nil
}

func (s *completeReplayAlertRepoSpy) ListAlerts(context.Context, requestcontext.RequestContext, alertrepo.ListFilter) ([]alertentity.Alert, error) {
	panic("not used")
}

func (s *completeReplayAlertRepoSpy) AcknowledgeAlert(context.Context, requestcontext.RequestContext, uint64, *uint64) (alertentity.Alert, bool, error) {
	panic("not used")
}

func (s *completeReplayAlertRepoSpy) ResolveAlert(context.Context, requestcontext.RequestContext, uint64) (alertentity.Alert, bool, error) {
	panic("not used")
}

func TestCompleteReplay_Unavailable(t *testing.T) {
	err := (Usecase{}).CompleteReplay(context.Background(), requestcontext.RequestContext{}, CompleteReplayInput{ReplaySessionID: 1, Status: "completed"})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestCompleteReplay_InvalidArgument(t *testing.T) {
	u := Usecase{ReplaySessions: &replayStatusRepoSpy{}}
	err := u.CompleteReplay(context.Background(), requestcontext.RequestContext{}, CompleteReplayInput{ReplaySessionID: 1, Status: "downloading"})
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestCompleteReplay_Success(t *testing.T) {
	repo := &replayStatusRepoSpy{}
	u := Usecase{ReplaySessions: repo}

	err := u.CompleteReplay(context.Background(), requestcontext.RequestContext{}, CompleteReplayInput{
		ReplaySessionID: 91,
		Status:          " completed ",
		SourceFrameRate: "12000/1001",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if repo.calls != 1 {
		t.Fatalf("calls=%d", repo.calls)
	}
	if repo.replaySessionID != 91 {
		t.Fatalf("replaySessionID=%d", repo.replaySessionID)
	}
	if repo.status != terminalStatusCompleted {
		t.Fatalf("status=%q", repo.status)
	}
	if repo.sourceFrameRate != "12000/1001" {
		t.Fatalf("sourceFrameRate=%q want 12000/1001", repo.sourceFrameRate)
	}
}

func TestCompleteReplay_FailedEmitsAlert(t *testing.T) {
	repo := &replayStatusRepoSpy{session: replaysessionentity.ReplaySession{ID: 91, DvrID: 10, CameraID: 22}}
	alerts := &completeReplayAlertRepoSpy{}
	u := Usecase{ReplaySessions: repo, Alerts: alerts}

	err := u.CompleteReplay(context.Background(), requestcontext.RequestContext{}, CompleteReplayInput{
		ReplaySessionID: 91,
		Status:          "failed",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(alerts.inputs) != 3 {
		t.Fatalf("alerts=%d want 3", len(alerts.inputs))
	}
	if alerts.inputs[0].AlertType != "REPLAY_INTERRUPTED" {
		t.Fatalf("alert_type=%q", alerts.inputs[0].AlertType)
	}
	if alerts.inputs[0].ResourceType == nil || *alerts.inputs[0].ResourceType != "replay_session" {
		t.Fatalf("resource_type=%v", alerts.inputs[0].ResourceType)
	}
	if alerts.inputs[0].ResourceID == nil || *alerts.inputs[0].ResourceID != 91 {
		t.Fatalf("resource_id=%v", alerts.inputs[0].ResourceID)
	}
	if alerts.inputs[1].ResourceType == nil || *alerts.inputs[1].ResourceType != "dvr" {
		t.Fatalf("dvr resource_type=%v", alerts.inputs[1].ResourceType)
	}
	if alerts.inputs[1].ResourceID == nil || *alerts.inputs[1].ResourceID != 10 {
		t.Fatalf("dvr resource_id=%v", alerts.inputs[1].ResourceID)
	}
	if alerts.inputs[2].ResourceType == nil || *alerts.inputs[2].ResourceType != "camera" {
		t.Fatalf("camera resource_type=%v", alerts.inputs[2].ResourceType)
	}
	if alerts.inputs[2].ResourceID == nil || *alerts.inputs[2].ResourceID != 22 {
		t.Fatalf("camera resource_id=%v", alerts.inputs[2].ResourceID)
	}
}

var _ replaysessionrepo.Repository = (*replayStatusRepoSpy)(nil)
var _ alertrepo.Repository = (*completeReplayAlertRepoSpy)(nil)
