package app

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	vmsopsuc "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	livestreamsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_stream_session"
)

type cleanupLiveSessionRepo struct {
	listed chan struct{}
}

func (r *cleanupLiveSessionRepo) CreateLiveStreamSession(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, string, uint32) (livestreamsessionentity.LiveStreamSession, error) {
	panic("not used")
}

func (r *cleanupLiveSessionRepo) ListLiveStreamSessions(context.Context, requestcontext.RequestContext, pagination.Pagination, livestreamsessionrepo.ListFilter) ([]livestreamsessionentity.LiveStreamSession, pagination.Meta, error) {
	panic("not used")
}

func (r *cleanupLiveSessionRepo) GetLiveStreamSession(context.Context, requestcontext.RequestContext, uint64) (livestreamsessionentity.LiveStreamSession, error) {
	panic("not used")
}

func (r *cleanupLiveSessionRepo) RenewLiveStreamSession(context.Context, requestcontext.RequestContext, uint64, *string, uint32) (livestreamsessionentity.LiveStreamSession, error) {
	panic("not used")
}

func (r *cleanupLiveSessionRepo) UpdateLiveStreamSessionStreamState(context.Context, requestcontext.RequestContext, uint64, livestreamsessionrepo.StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error) {
	panic("not used")
}

func (r *cleanupLiveSessionRepo) DeleteLiveStreamSession(context.Context, requestcontext.RequestContext, uint64) (livestreamsessionentity.DeleteResult, error) {
	panic("unguarded delete")
}

func (r *cleanupLiveSessionRepo) DeleteExpiredLiveStreamSession(context.Context, requestcontext.RequestContext, uint64) (livestreamsessionentity.DeleteResult, error) {
	return livestreamsessionentity.DeleteResult{
		Deleted: true,
		Session: livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: 1, CameraID: 10},
	}, nil
}

func (r *cleanupLiveSessionRepo) DeferExpiredLiveStreamSession(context.Context, requestcontext.RequestContext, uint64) (bool, uint32, error) {
	panic("not used")
}

func (r *cleanupLiveSessionRepo) CountActiveLiveStreamSessionsByCamera(context.Context, requestcontext.RequestContext, uint64) (uint32, error) {
	return 0, nil
}

func (r *cleanupLiveSessionRepo) ListExpiredLiveStreamSessions(context.Context, requestcontext.RequestContext, uint32) ([]livestreamsessionentity.LiveStreamSession, error) {
	select {
	case r.listed <- struct{}{}:
	default:
	}
	return []livestreamsessionentity.LiveStreamSession{{ID: 55, DvrID: 1, CameraID: 10}}, nil
}

type cleanupCameraRepo struct{}

func (cleanupCameraRepo) ListCameras(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, cameraentity.CameraStatus, uint32) ([]cameraentity.Camera, pagination.Meta, error) {
	panic("not used")
}

func (cleanupCameraRepo) GetCamera(context.Context, requestcontext.RequestContext, uint64) (cameraentity.Camera, error) {
	return cameraentity.Camera{ID: 10, DvrID: 1, Status: cameraentity.CameraStatusActive}, nil
}

func (cleanupCameraRepo) CreateCamera(context.Context, requestcontext.RequestContext, cameraentity.Camera) (cameraentity.Camera, error) {
	panic("not used")
}

func (cleanupCameraRepo) UpdateCamera(context.Context, requestcontext.RequestContext, uint64, cameraentity.CameraPatch) (cameraentity.Camera, error) {
	panic("not used")
}

func (cleanupCameraRepo) DeleteCamera(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("not used")
}

func (cleanupCameraRepo) ListCamerasByDvr(context.Context, requestcontext.RequestContext, uint64) ([]cameraentity.Camera, error) {
	panic("not used")
}

type cleanupEngineSpy struct {
	stopped chan interfaces.StopLiveInput
}

func (cleanupEngineSpy) DiscoverDvrCatalog(context.Context, requestcontext.RequestContext, interfaces.DiscoverDvrCatalogInput) (bool, interfaces.DvrCatalogSnapshot, string, error) {
	panic("not used")
}

func (cleanupEngineSpy) EnsureDvrSession(context.Context, requestcontext.RequestContext, interfaces.EnsureDvrSessionInput) (bool, interfaces.DvrSessionCheck, error) {
	panic("not used")
}

func (cleanupEngineSpy) StartLive(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (bool, string, string, error) {
	panic("not used")
}

func (cleanupEngineSpy) StopLive(context.Context, requestcontext.RequestContext, interfaces.StopLiveInput) (bool, string, error) {
	panic("unguarded stop")
}

func (s cleanupEngineSpy) StopLiveIfIdle(_ context.Context, _ requestcontext.RequestContext, in interfaces.StopLiveInput) (bool, string, error) {
	select {
	case s.stopped <- in:
	default:
	}
	return true, "stopped", nil
}

func (cleanupEngineSpy) StartRecord(context.Context, requestcontext.RequestContext, interfaces.StartRecordInput) (bool, string, uint64, error) {
	panic("not used")
}

func (cleanupEngineSpy) DownloadReplay(context.Context, requestcontext.RequestContext, interfaces.DownloadReplayInput) (bool, string, uint64, error) {
	panic("not used")
}

func TestStartLiveStreamCleanup_RunsCleanupLoop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	repo := &cleanupLiveSessionRepo{listed: make(chan struct{}, 1)}
	engine := cleanupEngineSpy{stopped: make(chan interfaces.StopLiveInput, 1)}

	startLiveStreamCleanup(ctx, vmsopsuc.Usecase{
		LiveStreamSessions: repo,
		Cameras:            cleanupCameraRepo{},
		Engine:             engine,
		GlobalTimeout:      time.Second,
	}, 10*time.Millisecond, 10, nil)

	select {
	case in := <-engine.stopped:
		if in.CameraID != 10 || in.DvrID != 1 {
			t.Fatalf("unexpected stop input: %+v", in)
		}
	case <-time.After(time.Second):
		t.Fatalf("expected cleanup loop to stop camera")
	}
}
