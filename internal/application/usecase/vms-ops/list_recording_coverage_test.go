package vmsops

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	schedule "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
)

func TestCoverageRejectsUnboundedWindow(t *testing.T) {
	now := time.Now().UTC()
	for _, span := range []time.Duration{-time.Second, 0, 31*24*time.Hour + time.Second, 31 * 24 * time.Hour} {
		_, err := (Usecase{}).ListRecordingCoverage(t.Context(), requestcontext.RequestContext{}, schedule.CoverageFilter{From: now, To: now.Add(span)})
		want := interfaces.ErrInvalidArgument
		if span == 31*24*time.Hour {
			want = interfaces.ErrUnavailable
		}
		if !errors.Is(err, want) {
			t.Fatalf("span %v: %v", span, err)
		}
	}
}

type coverageReaderSpy struct {
	schedule.Repository
	filter schedule.CoverageFilter
	calls  int
}

func (s *coverageReaderSpy) ListCoverage(_ context.Context, _ requestcontext.RequestContext, f schedule.CoverageFilter) (schedule.CoverageReport, error) {
	s.calls++
	s.filter = f
	return schedule.CoverageReport{NextPageToken: "Yg"}, nil
}

func TestCoveragePaginationValidationAndForwarding(t *testing.T) {
	now := time.Now().UTC()
	reader := &coverageReaderSpy{}
	u := Usecase{RecordingSchedules: reader}
	for _, f := range []schedule.CoverageFilter{
		{From: now, To: now.Add(time.Hour), PageSize: 501},
		{From: now, To: now.Add(time.Hour), PageToken: "YQ"},
		{From: now, To: now.Add(time.Hour), PageSize: 1, PageToken: "YQ=="},
	} {
		if _, err := u.ListRecordingCoverage(t.Context(), requestcontext.RequestContext{}, f); !errors.Is(err, interfaces.ErrInvalidArgument) {
			t.Fatalf("filter=%+v err=%v", f, err)
		}
	}
	if reader.calls != 0 {
		t.Fatalf("invalid pagination reached repository %d times", reader.calls)
	}
	f := schedule.CoverageFilter{From: now, To: now.Add(time.Hour), CondominiumID: 11, DvrID: 22, CameraID: 33, PageSize: 500, PageToken: "YQ"}
	report, err := u.ListRecordingCoverage(t.Context(), requestcontext.RequestContext{}, f)
	if err != nil || reader.calls != 1 || reader.filter != f || report.NextPageToken != "Yg" {
		t.Fatalf("filter=%+v calls=%d report=%+v err=%v", reader.filter, reader.calls, report, err)
	}
}
