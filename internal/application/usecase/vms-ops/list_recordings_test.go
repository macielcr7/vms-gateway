package vmsops

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
)

type recordingListRepoSpy struct {
	items  []recordingentity.Recording
	meta   pagination.Meta
	filter recordingrepo.ListFilter
	p      pagination.Pagination
}

func (s *recordingListRepoSpy) ListRecordings(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, filter recordingrepo.ListFilter) ([]recordingentity.Recording, pagination.Meta, error) {
	s.filter = filter
	s.p = p
	return s.items, s.meta, nil
}

func (s *recordingListRepoSpy) CreateRecording(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, recordingentity.RecordingType, time.Time, time.Time, uint32, string) (recordingentity.Recording, error) {
	panic("unexpected call to CreateRecording")
}

func (s *recordingListRepoSpy) GetRecording(context.Context, requestcontext.RequestContext, uint64) (recordingentity.Recording, error) {
	panic("unexpected call to GetRecording")
}

func (s *recordingListRepoSpy) UpdateRecordingStatus(context.Context, requestcontext.RequestContext, uint64, string, string, string, *uint64) error {
	panic("unexpected call to UpdateRecordingStatus")
}

func (s *recordingListRepoSpy) SetReplacementRecording(context.Context, requestcontext.RequestContext, uint64, uint64) error {
	panic("unexpected call to SetReplacementRecording")
}

func (s *recordingListRepoSpy) SetRootRecording(context.Context, requestcontext.RequestContext, uint64, uint64) error {
	panic("unexpected call to SetRootRecording")
}

func TestListRecordings_Unavailable(t *testing.T) {
	_, _, err := (Usecase{}).ListRecordings(context.Background(), requestcontext.RequestContext{}, pagination.Pagination{}, recordingrepo.ListFilter{})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestListRecordings_Success(t *testing.T) {
	repo := &recordingListRepoSpy{
		items: []recordingentity.Recording{{ID: 44}},
		meta:  pagination.Meta{Page: 1, PerPage: 20, Total: 1},
	}
	out, meta, err := (Usecase{Recordings: repo}).ListRecordings(context.Background(), requestcontext.RequestContext{}, pagination.Pagination{
		Page:    1,
		PerPage: 20,
		Sort:    "start_time",
		Order:   "desc",
		Query:   "recording_44",
	}, recordingrepo.ListFilter{Status: "completed", CameraID: 9})
	if err != nil {
		t.Fatalf("ListRecordings error: %v", err)
	}
	if len(out) != 1 || out[0].ID != 44 {
		t.Fatalf("out=%+v", out)
	}
	if meta.Total != 1 {
		t.Fatalf("meta=%+v", meta)
	}
	if repo.filter.CameraID != 9 || repo.filter.Status != "completed" || repo.p.Sort != "start_time" {
		t.Fatalf("repo.filter=%+v repo.p=%+v", repo.filter, repo.p)
	}
}
