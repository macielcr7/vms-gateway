package vmsops

import (
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
	replayrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
)

func TestMediaListingsRequireBoundedCameraWindow(t *testing.T) {
	recordings, replays := &recordingListRepoSpy{}, &replayListRepoSpy{}
	uc := Usecase{Recordings: recordings, ReplaySessions: replays}
	ctx, page := requestcontext.RequestContext{}, pagination.Pagination{}
	from := time.Date(2026, 6, 12, 9, 0, 0, 0, time.FixedZone("UTC-3", -3*3600))
	to := from.UTC().Add(24 * time.Hour)
	late := to.Add(time.Nanosecond)
	for _, tc := range []struct {
		camera   uint64
		from, to *time.Time
		want     error
	}{
		{0, &from, &to, interfaces.ErrInvalidArgument},
		{1, &from, nil, interfaces.ErrInvalidArgument},
		{1, nil, &to, interfaces.ErrInvalidArgument},
		{1, &from, &from, interfaces.ErrInvalidArgument},
		{1, &to, &from, interfaces.ErrInvalidArgument},
		{1, &from, &late, interfaces.ErrInvalidArgument},
		{1, &from, &to, nil},
	} {
		_, _, a := uc.ListRecordings(t.Context(), ctx, page, recordingrepo.ListFilter{CameraID: tc.camera, From: tc.from, To: tc.to})
		_, _, b := uc.ListReplaySessions(t.Context(), ctx, page, replayrepo.ListFilter{CameraID: tc.camera, From: tc.from, To: tc.to})
		if a != tc.want || b != tc.want {
			t.Fatalf("case %+v: recording err=%v replay err=%v", tc, a, b)
		}
	}
	if recordings.filter.From != &from || recordings.filter.To != &to || replays.gotF.From != &from || replays.gotF.To != &to {
		t.Fatal("time window missing from repository filters")
	}
}
