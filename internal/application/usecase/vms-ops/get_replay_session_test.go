package vmsops

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	replaysessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	replaysessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
)

type replayLookupRepoSpy struct {
	session replaysessionentity.ReplaySession
	err     error
}

func (s *replayLookupRepoSpy) CreateReplaySession(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, time.Time, time.Time, string) (replaysessionentity.ReplaySession, error) {
	panic("not used")
}

func (s *replayLookupRepoSpy) ListReplaySessions(context.Context, requestcontext.RequestContext, pagination.Pagination, replaysessionrepo.ListFilter) ([]replaysessionentity.ReplaySession, pagination.Meta, error) {
	panic("not used")
}

func (s *replayLookupRepoSpy) GetReplaySession(context.Context, requestcontext.RequestContext, uint64) (replaysessionentity.ReplaySession, error) {
	if s.err != nil {
		return replaysessionentity.ReplaySession{}, s.err
	}
	return s.session, nil
}

func (s *replayLookupRepoSpy) UpdateReplaySessionStatus(context.Context, requestcontext.RequestContext, uint64, string, string, string) error {
	panic("not used")
}

func (s *replayLookupRepoSpy) ResetReplaySessionForRecover(context.Context, requestcontext.RequestContext, uint64) error {
	panic("not used")
}

func TestGetReplaySession_Unavailable(t *testing.T) {
	_, err := (Usecase{}).GetReplaySession(context.Background(), requestcontext.RequestContext{}, 1)
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestGetReplaySession_InvalidArgumentWhenIDZero(t *testing.T) {
	u := Usecase{ReplaySessions: &replayLookupRepoSpy{}}
	_, err := u.GetReplaySession(context.Background(), requestcontext.RequestContext{}, 0)
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestGetReplaySession_Success(t *testing.T) {
	u := Usecase{ReplaySessions: &replayLookupRepoSpy{
		session: replaysessionentity.ReplaySession{ID: 91, DvrID: 10, CameraID: 20, Status: "processing"},
	}}

	got, err := u.GetReplaySession(context.Background(), requestcontext.RequestContext{}, 91)
	if err != nil {
		t.Fatalf("GetReplaySession error: %v", err)
	}
	if got.ID != 91 || got.CameraID != 20 {
		t.Fatalf("got=%+v", got)
	}
}
