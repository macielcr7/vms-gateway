package vmsops

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	periodrecordingrequestentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/period_recording_request"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	periodrecordingrequestrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/period_recording_request"
)

type dvrRuntimeRepoStub struct {
	dvr dvrentity.Dvr
	err error
}

func (s dvrRuntimeRepoStub) ListDvrs(context.Context, requestcontext.RequestContext, pagination.Pagination, dvrentity.DvrStatus, string) ([]dvrentity.Dvr, pagination.Meta, error) {
	panic("unexpected call")
}
func (s dvrRuntimeRepoStub) GetDvr(context.Context, requestcontext.RequestContext, uint64) (dvrentity.Dvr, error) {
	panic("unexpected call")
}
func (s dvrRuntimeRepoStub) CreateDvr(context.Context, requestcontext.RequestContext, dvrentity.Dvr, string) (dvrentity.Dvr, error) {
	panic("unexpected call")
}
func (s dvrRuntimeRepoStub) UpdateDvr(context.Context, requestcontext.RequestContext, uint64, dvrentity.DvrPatch) (dvrentity.Dvr, error) {
	panic("unexpected call")
}
func (s dvrRuntimeRepoStub) DeleteDvr(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("unexpected call")
}
func (s dvrRuntimeRepoStub) GetDvrRuntime(context.Context, requestcontext.RequestContext, uint64) (dvrentity.Dvr, error) {
	return s.dvr, s.err
}

type cameraRepoStub struct {
	camera cameraentity.Camera
	err    error
}

func (s cameraRepoStub) ListCameras(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, cameraentity.CameraStatus, uint32) ([]cameraentity.Camera, pagination.Meta, error) {
	panic("unexpected call")
}
func (s cameraRepoStub) GetCamera(context.Context, requestcontext.RequestContext, uint64) (cameraentity.Camera, error) {
	return s.camera, s.err
}
func (s cameraRepoStub) CreateCamera(context.Context, requestcontext.RequestContext, cameraentity.Camera) (cameraentity.Camera, error) {
	panic("unexpected call")
}
func (s cameraRepoStub) UpdateCamera(context.Context, requestcontext.RequestContext, uint64, cameraentity.CameraPatch) (cameraentity.Camera, error) {
	panic("unexpected call")
}
func (s cameraRepoStub) DeleteCamera(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("unexpected call")
}
func (s cameraRepoStub) ListCamerasByDvr(context.Context, requestcontext.RequestContext, uint64) ([]cameraentity.Camera, error) {
	panic("unexpected call")
}

type periodRecordingRepoSpy struct {
	assisted bool
	created  periodrecordingrequestentity.PeriodRecordingRequest
	err      error
	input    struct {
		dvrID     uint64
		cameraID  uint64
		userID    uint64
		start     time.Time
		end       time.Time
		releaseAt time.Time
	}
}

func (s *periodRecordingRepoSpy) ListPeriodRecordingRequests(context.Context, requestcontext.RequestContext, pagination.Pagination, periodrecordingrequestrepo.ListFilter) ([]periodrecordingrequestentity.PeriodRecordingRequest, pagination.Meta, error) {
	panic("unexpected call")
}
func (s *periodRecordingRepoSpy) CreatePeriodRecordingRequest(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, start, end, releaseAt time.Time, assisted bool) (periodrecordingrequestentity.PeriodRecordingRequest, error) {
	s.assisted = assisted
	s.input.dvrID = dvrID
	s.input.cameraID = cameraID
	s.input.userID = userID
	s.input.start = start
	s.input.end = end
	s.input.releaseAt = releaseAt
	if s.err != nil {
		return periodrecordingrequestentity.PeriodRecordingRequest{}, s.err
	}
	return s.created, nil
}
func (s *periodRecordingRepoSpy) GetPeriodRecordingRequest(context.Context, requestcontext.RequestContext, uint64) (periodrecordingrequestentity.PeriodRecordingRequest, error) {
	panic("unexpected call")
}

type replayRangeProviderStub struct {
	max time.Duration
}

func (s replayRangeProviderStub) MaxReplayRange(context.Context, requestcontext.RequestContext) time.Duration {
	return s.max
}

func TestCreatePeriodRecordingRequest_Unavailable(t *testing.T) {
	_, err := (Usecase{}).CreatePeriodRecordingRequest(context.Background(), requestcontext.RequestContext{}, 1, 1, 1, time.Now(), time.Now().Add(time.Minute))
	if !errors.Is(err, interfaces.ErrUnavailable) {
		t.Fatalf("err=%v", err)
	}
}

func TestCreatePeriodRecordingRequest_RejectsRangeAboveLimit(t *testing.T) {
	u := Usecase{
		Dvrs: dvrRuntimeRepoStub{dvr: dvrentity.Dvr{ID: 1, Status: dvrentity.DvrStatusActive}},
		Cameras: cameraRepoStub{camera: cameraentity.Camera{
			ID:               2,
			DvrID:            1,
			Status:           cameraentity.CameraStatusActive,
			RecordingEnabled: true,
		}},
		PeriodRecordingRequests: &periodRecordingRepoSpy{},
		ReplayMaxRangeProvider:  replayRangeProviderStub{max: 5 * time.Minute},
	}

	_, err := u.CreatePeriodRecordingRequest(context.Background(), requestcontext.RequestContext{}, 1, 2, 9, time.Date(2026, 3, 20, 11, 58, 0, 0, time.UTC), time.Date(2026, 3, 20, 12, 4, 0, 0, time.UTC))
	if !errors.Is(err, interfaces.ErrInvalidArgument) {
		t.Fatalf("err=%v", err)
	}
}

func TestCreatePeriodRecordingRequest_Success(t *testing.T) {
	repo := &periodRecordingRepoSpy{created: periodrecordingrequestentity.PeriodRecordingRequest{ID: 12}}
	u := Usecase{
		Dvrs: dvrRuntimeRepoStub{dvr: dvrentity.Dvr{ID: 1, Status: dvrentity.DvrStatusActive}},
		Cameras: cameraRepoStub{camera: cameraentity.Camera{
			ID:               2,
			DvrID:            1,
			Status:           cameraentity.CameraStatusActive,
			RecordingEnabled: true,
		}},
		PeriodRecordingRequests: repo,
		ReplayMaxRangeProvider:  replayRangeProviderStub{max: 10 * time.Minute},
	}

	start := time.Date(2026, 3, 20, 11, 58, 0, 0, time.UTC)
	end := time.Date(2026, 3, 20, 12, 4, 0, 0, time.UTC)
	got, err := u.CreatePeriodRecordingRequest(context.Background(), requestcontext.RequestContext{}, 1, 2, 9, start, end)
	if err != nil {
		t.Fatalf("CreatePeriodRecordingRequest error: %v", err)
	}
	if got.ID != 12 {
		t.Fatalf("got=%+v", got)
	}
	if repo.input.releaseAt.Sub(end) != 59*time.Second {
		t.Fatalf("releaseAt=%v end=%v", repo.input.releaseAt, end)
	}
}

func TestTimelineRecoveryUsesGuardedPathAndReplayLimit(t *testing.T) {
	spy := &periodRecordingRepoSpy{}
	u := Usecase{
		Dvrs:                    dvrRuntimeRepoStub{dvr: dvrentity.Dvr{ID: 1, Status: dvrentity.DvrStatusActive}},
		Cameras:                 cameraRepoStub{camera: cameraentity.Camera{ID: 2, DvrID: 1, Status: cameraentity.CameraStatusActive, RecordingEnabled: true}},
		PeriodRecordingRequests: spy, ReplayMaxRangeProvider: replayRangeProviderStub{max: time.Minute},
	}
	ctx := context.Background()
	rctx := requestcontext.RequestContext{}
	from := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	for _, to := range []time.Time{from, from.Add(-time.Second), from.Add(time.Nanosecond), from.Add(61 * time.Second), time.Now().Add(time.Hour)} {
		if _, err := u.CreateTimelineRecovery(ctx, rctx, 1, 2, 9, from, to); !errors.Is(err, interfaces.ErrInvalidArgument) {
			t.Errorf("invalid interval %v: %v", to, err)
		}
	}
	if _, err := u.CreateTimelineRecovery(ctx, rctx, 3, 2, 9, from, from.Add(time.Minute)); !errors.Is(err, interfaces.ErrConflict) || spy.assisted {
		t.Fatal("unexpected camera")
	}
	if _, err := u.CreateTimelineRecovery(ctx, rctx, 1, 2, 9, from, from.Add(time.Minute)); err != nil || !spy.assisted || spy.input.userID != 9 {
		t.Fatalf("guarded request %v %+v", err, spy)
	}
}
