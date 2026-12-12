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

type replayListRepoSpy struct {
	items []replaysessionentity.ReplaySession
	meta  pagination.Meta
	gotP  pagination.Pagination
	gotF  replaysessionrepo.ListFilter
}

func (s *replayListRepoSpy) ListReplaySessions(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, filter replaysessionrepo.ListFilter) ([]replaysessionentity.ReplaySession, pagination.Meta, error) {
	s.gotP = p
	s.gotF = filter
	return s.items, s.meta, nil
}

func (s *replayListRepoSpy) CreateReplaySession(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, time.Time, time.Time, string) (replaysessionentity.ReplaySession, error) {
	panic("not used")
}

func (s *replayListRepoSpy) GetReplaySession(context.Context, requestcontext.RequestContext, uint64) (replaysessionentity.ReplaySession, error) {
	panic("not used")
}

func (s *replayListRepoSpy) UpdateReplaySessionStatus(context.Context, requestcontext.RequestContext, uint64, string, string, string) error {
	panic("not used")
}

func (s *replayListRepoSpy) ResetReplaySessionForRecover(context.Context, requestcontext.RequestContext, uint64) error {
	panic("not used")
}

func TestListReplaySessions_Unavailable(t *testing.T) {
	_, _, err := (Usecase{}).ListReplaySessions(context.Background(), requestcontext.RequestContext{}, pagination.Pagination{}, replaysessionrepo.ListFilter{})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestListReplaySessions_Success(t *testing.T) {
	repo := &replayListRepoSpy{
		items: []replaysessionentity.ReplaySession{{ID: 8}},
		meta:  pagination.Meta{Page: 1, PerPage: 20, Total: 1},
	}

	items, meta, err := (Usecase{ReplaySessions: repo}).ListReplaySessions(context.Background(), requestcontext.RequestContext{}, pagination.Pagination{
		Page:    1,
		PerPage: 20,
		Sort:    "start_time",
		Order:   "desc",
	}, replaysessionrepo.ListFilter{DvrID: 1, CameraID: 2, Status: "failed", Query: "replay"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(items) != 1 || items[0].ID != 8 {
		t.Fatalf("items=%+v", items)
	}
	if meta.Total != 1 {
		t.Fatalf("meta=%+v", meta)
	}
	if repo.gotF.DvrID != 1 || repo.gotF.CameraID != 2 || repo.gotF.Status != "failed" {
		t.Fatalf("filter=%+v", repo.gotF)
	}
}
