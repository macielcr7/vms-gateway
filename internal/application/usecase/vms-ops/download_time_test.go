package vmsops

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	replaysessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
	timerange "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/time_range"
	camerarepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/camera"
	dvrrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/catalog/dvr"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	replaysessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
)

func TestDownloadTime_Unavailable(t *testing.T) {
	_, err := (Usecase{}).DownloadTime(context.Background(), requestcontext.RequestContext{}, 1, 1, nil)
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable")
	}
}

type fakeReplayMaxRangeProvider struct {
	d     time.Duration
	calls int
}

func (f *fakeReplayMaxRangeProvider) MaxReplayRange(_ context.Context, _ requestcontext.RequestContext) time.Duration {
	f.calls++
	return f.d
}

type fakeDvrsRepo struct {
	dvr dvr.Dvr
}

func (r fakeDvrsRepo) ListDvrs(context.Context, requestcontext.RequestContext, pagination.Pagination, dvr.DvrStatus, string) ([]dvr.Dvr, pagination.Meta, error) {
	panic("not used")
}
func (r fakeDvrsRepo) GetDvr(context.Context, requestcontext.RequestContext, uint64) (dvr.Dvr, error) {
	panic("not used")
}
func (r fakeDvrsRepo) CreateDvr(context.Context, requestcontext.RequestContext, dvr.Dvr, string) (dvr.Dvr, error) {
	panic("not used")
}
func (r fakeDvrsRepo) UpdateDvr(context.Context, requestcontext.RequestContext, uint64, dvr.DvrPatch) (dvr.Dvr, error) {
	panic("not used")
}
func (r fakeDvrsRepo) DeleteDvr(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("not used")
}
func (r fakeDvrsRepo) GetDvrRuntime(context.Context, requestcontext.RequestContext, uint64) (dvr.Dvr, error) {
	return r.dvr, nil
}

type fakeCamerasRepo struct {
	cams []camera.Camera
}

func (r fakeCamerasRepo) ListCameras(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, camera.CameraStatus, uint32) ([]camera.Camera, pagination.Meta, error) {
	panic("not used")
}
func (r fakeCamerasRepo) GetCamera(_ context.Context, _ requestcontext.RequestContext, cameraID uint64) (camera.Camera, error) {
	for _, cam := range r.cams {
		if cam.ID == cameraID {
			return cam, nil
		}
	}
	panic("not used")
}
func (r fakeCamerasRepo) CreateCamera(context.Context, requestcontext.RequestContext, camera.Camera) (camera.Camera, error) {
	panic("not used")
}
func (r fakeCamerasRepo) UpdateCamera(context.Context, requestcontext.RequestContext, uint64, camera.CameraPatch) (camera.Camera, error) {
	panic("not used")
}
func (r fakeCamerasRepo) DeleteCamera(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("not used")
}
func (r fakeCamerasRepo) ListCamerasByDvr(context.Context, requestcontext.RequestContext, uint64) ([]camera.Camera, error) {
	return r.cams, nil
}

type panicReplaySessionsRepo struct{}

func (panicReplaySessionsRepo) CreateReplaySession(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, time.Time, time.Time, string) (replaysessionentity.ReplaySession, error) {
	panic("not used")
}
func (panicReplaySessionsRepo) ListReplaySessions(context.Context, requestcontext.RequestContext, pagination.Pagination, replaysessionrepo.ListFilter) ([]replaysessionentity.ReplaySession, pagination.Meta, error) {
	panic("not used")
}
func (panicReplaySessionsRepo) GetReplaySession(context.Context, requestcontext.RequestContext, uint64) (replaysessionentity.ReplaySession, error) {
	panic("not used")
}
func (panicReplaySessionsRepo) UpdateReplaySessionStatus(context.Context, requestcontext.RequestContext, uint64, string, string, string) error {
	panic("not used")
}
func (panicReplaySessionsRepo) ResetReplaySessionForRecover(context.Context, requestcontext.RequestContext, uint64) error {
	panic("not used")
}

type replaySessionsReuseSpy struct {
	items       []replaysessionentity.ReplaySession
	createCalls int
	listCalls   int
}

func (s *replaySessionsReuseSpy) CreateReplaySession(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, time.Time, time.Time, string) (replaysessionentity.ReplaySession, error) {
	s.createCalls++
	return replaysessionentity.ReplaySession{}, nil
}

func (s *replaySessionsReuseSpy) ListReplaySessions(context.Context, requestcontext.RequestContext, pagination.Pagination, replaysessionrepo.ListFilter) ([]replaysessionentity.ReplaySession, pagination.Meta, error) {
	s.listCalls++
	return s.items, pagination.Meta{Page: 1, PerPage: uint32(len(s.items)), Total: uint64(len(s.items))}, nil
}

func (s *replaySessionsReuseSpy) GetReplaySession(context.Context, requestcontext.RequestContext, uint64) (replaysessionentity.ReplaySession, error) {
	panic("not used")
}

func (s *replaySessionsReuseSpy) UpdateReplaySessionStatus(context.Context, requestcontext.RequestContext, uint64, string, string, string) error {
	panic("not used")
}

func (s *replaySessionsReuseSpy) ResetReplaySessionForRecover(context.Context, requestcontext.RequestContext, uint64) error {
	panic("not used")
}

type panicEnginePort struct{}

func (panicEnginePort) DiscoverDvrCatalog(context.Context, requestcontext.RequestContext, interfaces.DiscoverDvrCatalogInput) (bool, interfaces.DvrCatalogSnapshot, string, error) {
	panic("not used")
}

func (panicEnginePort) EnsureDvrSession(context.Context, requestcontext.RequestContext, interfaces.EnsureDvrSessionInput) (bool, interfaces.DvrSessionCheck, error) {
	panic("not used")
}

func (panicEnginePort) StartLive(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (bool, string, string, error) {
	panic("not used")
}
func (panicEnginePort) StopLive(context.Context, requestcontext.RequestContext, interfaces.StopLiveInput) (bool, string, error) {
	panic("not used")
}
func (panicEnginePort) StartRecord(context.Context, requestcontext.RequestContext, interfaces.StartRecordInput) (bool, string, uint64, error) {
	panic("not used")
}
func (panicEnginePort) DownloadReplay(context.Context, requestcontext.RequestContext, interfaces.DownloadReplayInput) (bool, string, uint64, error) {
	panic("not used")
}

type replayReuseEngineSpy struct {
	downloadCalls int
}

func (s *replayReuseEngineSpy) DiscoverDvrCatalog(context.Context, requestcontext.RequestContext, interfaces.DiscoverDvrCatalogInput) (bool, interfaces.DvrCatalogSnapshot, string, error) {
	panic("not used")
}

func (s *replayReuseEngineSpy) EnsureDvrSession(context.Context, requestcontext.RequestContext, interfaces.EnsureDvrSessionInput) (bool, interfaces.DvrSessionCheck, error) {
	panic("not used")
}

func (s *replayReuseEngineSpy) StartLive(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (bool, string, string, error) {
	panic("not used")
}

func (s *replayReuseEngineSpy) StopLive(context.Context, requestcontext.RequestContext, interfaces.StopLiveInput) (bool, string, error) {
	panic("not used")
}

func (s *replayReuseEngineSpy) StartRecord(context.Context, requestcontext.RequestContext, interfaces.StartRecordInput) (bool, string, uint64, error) {
	panic("not used")
}

func (s *replayReuseEngineSpy) DownloadReplay(context.Context, requestcontext.RequestContext, interfaces.DownloadReplayInput) (bool, string, uint64, error) {
	s.downloadCalls++
	return false, "", 0, nil
}

func TestDownloadTime_TimeRangeTooLarge_UsesProvider(t *testing.T) {
	provider := &fakeReplayMaxRangeProvider{d: 1 * time.Second}

	u := Usecase{
		Dvrs:                   fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, IPAddress: "127.0.0.1"}},
		Cameras:                fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Status: camera.CameraStatusActive, RecordingEnabled: true}}},
		ReplaySessions:         panicReplaySessionsRepo{},
		Engine:                 panicEnginePort{},
		ReplayMaxRangeProvider: provider,
		PerCameraTimeout:       1 * time.Second,
		GlobalTimeout:          1 * time.Second,
	}

	start := time.Date(2026, 2, 28, 10, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Second)
	tr, err := timerange.NewTimeRange(start, end)
	if err != nil {
		t.Fatalf("unexpected time range err: %v", err)
	}

	out, err := u.DownloadTime(context.Background(), requestcontext.RequestContext{}, 1, 1, []DownloadTimeItem{
		{CameraID: 10, TimeRange: tr},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider.calls=%d, want %d", provider.calls, 1)
	}

	res, ok := out[10]
	if !ok {
		t.Fatalf("missing result for camera 10")
	}
	if res.Status != "skipped" || res.Message != "time_range_too_large" {
		t.Fatalf("status=%q message=%q, want skipped/time_range_too_large", res.Status, res.Message)
	}
}

func TestDownloadTime_ReusesEquivalentCompletedReplay(t *testing.T) {
	start := time.Date(2026, 3, 14, 18, 0, 0, 0, time.UTC)
	end := start.Add(time.Minute)
	tr, err := timerange.NewTimeRange(start, end)
	if err != nil {
		t.Fatalf("unexpected time range err: %v", err)
	}

	replaySessions := &replaySessionsReuseSpy{
		items: []replaysessionentity.ReplaySession{
			{
				ID:               8,
				DvrID:            1,
				CameraID:         2,
				Status:           "completed",
				StartTime:        start,
				EndTime:          end,
				Mp4FilePath:      "replays/2026/03/14/replay_8.mp4",
				ConversionStatus: "completed",
			},
		},
	}
	engine := &replayReuseEngineSpy{}

	u := Usecase{
		Dvrs:             fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, Status: dvr.DvrStatusActive, IPAddress: "127.0.0.1"}},
		Cameras:          fakeCamerasRepo{cams: []camera.Camera{{ID: 2, DvrID: 1, Status: camera.CameraStatusActive, RecordingEnabled: true}}},
		ReplaySessions:   replaySessions,
		Engine:           engine,
		PerCameraTimeout: time.Second,
		GlobalTimeout:    time.Second,
	}

	out, err := u.DownloadTime(context.Background(), requestcontext.RequestContext{}, 1, 1, []DownloadTimeItem{
		{CameraID: 2, TimeRange: tr},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	res, ok := out[2]
	if !ok {
		t.Fatalf("missing result for camera 2")
	}
	if res.Status != "started" || res.Message != "already_available" || res.ReplaySessionID != 8 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if replaySessions.createCalls != 0 {
		t.Fatalf("createCalls=%d want 0", replaySessions.createCalls)
	}
	if engine.downloadCalls != 0 {
		t.Fatalf("downloadCalls=%d want 0", engine.downloadCalls)
	}
}

var _ interfaces.ReplayMaxRangeProvider = (*fakeReplayMaxRangeProvider)(nil)
var _ dvrrepo.Repository = fakeDvrsRepo{}
var _ camerarepo.Repository = fakeCamerasRepo{}
var _ replaysessionrepo.Repository = panicReplaySessionsRepo{}
var _ replaysessionrepo.Repository = (*replaySessionsReuseSpy)(nil)
var _ interfaces.EnginePort = panicEnginePort{}
var _ interfaces.EnginePort = (*replayReuseEngineSpy)(nil)
