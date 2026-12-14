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
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	replaysessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/replay_session"
)

type replayRecoveryRepoSpy struct {
	getFn    func(context.Context, requestcontext.RequestContext, uint64) (replaysessionentity.ReplaySession, error)
	listFn   func(context.Context, requestcontext.RequestContext, pagination.Pagination, replaysessionrepo.ListFilter) ([]replaysessionentity.ReplaySession, pagination.Meta, error)
	createFn func(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, time.Time, time.Time, string) (replaysessionentity.ReplaySession, error)
	updateFn func(context.Context, requestcontext.RequestContext, uint64, string, string) error
	resetFn  func(context.Context, requestcontext.RequestContext, uint64) error
}

func (s replayRecoveryRepoSpy) CreateReplaySession(ctx context.Context, rctx requestcontext.RequestContext, dvrID, cameraID, userID uint64, start, end time.Time, filePath string) (replaysessionentity.ReplaySession, error) {
	return s.createFn(ctx, rctx, dvrID, cameraID, userID, start, end, filePath)
}

func (s replayRecoveryRepoSpy) ListReplaySessions(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, filter replaysessionrepo.ListFilter) ([]replaysessionentity.ReplaySession, pagination.Meta, error) {
	if s.listFn == nil {
		panic("not used")
	}
	return s.listFn(ctx, rctx, p, filter)
}

func (s replayRecoveryRepoSpy) GetReplaySession(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID uint64) (replaysessionentity.ReplaySession, error) {
	return s.getFn(ctx, rctx, replaySessionID)
}

func (s replayRecoveryRepoSpy) UpdateReplaySessionStatus(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID uint64, status, conversionError, _ string) error {
	return s.updateFn(ctx, rctx, replaySessionID, status, conversionError)
}

func (s replayRecoveryRepoSpy) ReserveReplayRecovery(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID, generation uint64) (replaysessionentity.ReplaySession, bool, error) {
	if err := s.resetFn(ctx, rctx, replaySessionID); err != nil {
		return replaysessionentity.ReplaySession{}, false, err
	}
	attempt, err := s.getFn(ctx, rctx, replaySessionID)
	attempt.Status = "pending"
	attempt.ConversionStatus = "pending"
	attempt.CaptureGeneration = generation + 1
	attempt.FilePath = "replays/attempt_1/replay_55.dav"
	return attempt, true, err
}

func (s replayRecoveryRepoSpy) UpdateReplayCapture(ctx context.Context, rctx requestcontext.RequestContext, replaySessionID, generation uint64, status, message, _ string) (replaysessionrepo.CaptureResult, error) {
	if generation != 1 {
		return replaysessionrepo.CaptureResult{}, interfaces.ErrConflict
	}
	return replaysessionrepo.CaptureResult{Accepted: true, Changed: true}, s.updateFn(ctx, rctx, replaySessionID, status, message)
}

func TestRecoverReplaySession_ReopensFailedReplay(t *testing.T) {
	reset := false
	updated := false
	engineCalled := false
	sourceStart := time.Date(2026, 3, 10, 10, 0, 0, 0, time.UTC)
	sourceEnd := sourceStart.Add(30 * time.Minute)

	u := Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, IPAddress: "127.0.0.1", Status: dvr.DvrStatusActive}},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{
			ID:               10,
			DvrID:            1,
			Channel:          2,
			StreamType:       camera.StreamTypeMain,
			Status:           camera.CameraStatusActive,
			RecordingEnabled: true,
		}}},
		ReplaySessions: replayRecoveryRepoSpy{
			getFn: func(_ context.Context, _ requestcontext.RequestContext, replaySessionID uint64) (replaysessionentity.ReplaySession, error) {
				if replaySessionID != 55 {
					t.Fatalf("replay_session_id=%d want 55", replaySessionID)
				}
				return replaysessionentity.ReplaySession{
					ID:        55,
					DvrID:     1,
					CameraID:  10,
					UserID:    77,
					StartTime: sourceStart,
					EndTime:   sourceEnd,
					Status:    "failed",
					FilePath:  "replays/replay_55.dav",
				}, nil
			},
			listFn: func(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, filter replaysessionrepo.ListFilter) ([]replaysessionentity.ReplaySession, pagination.Meta, error) {
				if p.Page != 1 || p.PerPage != 100 {
					t.Fatalf("unexpected pagination: %+v", p)
				}
				if filter.DvrID != 1 || filter.CameraID != 10 || filter.Status != "completed" {
					t.Fatalf("unexpected filter: %+v", filter)
				}
				return nil, pagination.Meta{}, nil
			},
			createFn: func(_ context.Context, _ requestcontext.RequestContext, dvrID, cameraID, userID uint64, start, end time.Time, _ string) (replaysessionentity.ReplaySession, error) {
				t.Fatal("create should not be called")
				return replaysessionentity.ReplaySession{}, nil
			},
			updateFn: func(_ context.Context, _ requestcontext.RequestContext, replaySessionID uint64, status string, conversionError string) error {
				updated = true
				if replaySessionID != 55 || status != "downloading" || conversionError != "" {
					t.Fatalf("unexpected update replay=%d status=%q err=%q", replaySessionID, status, conversionError)
				}
				return nil
			},
			resetFn: func(_ context.Context, _ requestcontext.RequestContext, replaySessionID uint64) error {
				reset = true
				if replaySessionID != 55 {
					t.Fatalf("unexpected reset replay=%d", replaySessionID)
				}
				return nil
			},
		},
		Engine: liveEngineSpy{
			downloadReplayFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.DownloadReplayInput) (bool, string, uint64, error) {
				engineCalled = true
				if in.ReplaySessionID != 55 || in.CameraID != 10 || in.Channel != 2 {
					t.Fatalf("unexpected download input: %+v", in)
				}
				if !in.Start.Equal(sourceStart) || !in.End.Equal(sourceEnd) {
					t.Fatalf("unexpected download range %v-%v", in.Start, in.End)
				}
				if in.FilePath != "replays/attempt_1/replay_55.dav" || in.CaptureGeneration != 1 {
					t.Fatalf("unexpected replay attempt: %+v", in)
				}
				return true, "", 0, nil
			},
		},
		GlobalTimeout: time.Second,
	}

	out, err := u.RecoverReplaySession(context.Background(), requestcontext.RequestContext{UserID: 77}, 55)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !reset || !updated || !engineCalled {
		t.Fatalf("reset=%v updated=%v engineCalled=%v", reset, updated, engineCalled)
	}
	if !out.Recovered || out.Message != "recovered" {
		t.Fatalf("unexpected output: %+v", out)
	}
	if out.ReplaySession.ID != 55 {
		t.Fatalf("replay=%d want 55", out.ReplaySession.ID)
	}
	if out.ReplaySession.Status != "downloading" {
		t.Fatalf("status=%q want downloading", out.ReplaySession.Status)
	}
	if out.ReplaySession.ConversionStatus != "pending" {
		t.Fatalf("conversion_status=%q want pending", out.ReplaySession.ConversionStatus)
	}
}

func TestRecoverReplaySession_ReusesEquivalentCompletedReplay(t *testing.T) {
	listCalled := false
	resetCalled := false
	updateCalled := false

	sourceStart := time.Date(2026, 3, 10, 10, 0, 0, 0, time.UTC)
	sourceEnd := sourceStart.Add(30 * time.Minute)
	completed := replaysessionentity.ReplaySession{
		ID:               88,
		DvrID:            1,
		CameraID:         10,
		UserID:           99,
		StartTime:        sourceStart,
		EndTime:          sourceEnd,
		Status:           "completed",
		ConversionStatus: "completed",
		Mp4FilePath:      "replays/replay_88.mp4",
	}

	u := Usecase{
		Dvrs:          fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, Status: dvr.DvrStatusActive}},
		Cameras:       fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Status: camera.CameraStatusActive, RecordingEnabled: true}}},
		Engine:        panicEnginePort{},
		GlobalTimeout: time.Second,
		ReplaySessions: replayRecoveryRepoSpy{
			getFn: func(_ context.Context, _ requestcontext.RequestContext, replaySessionID uint64) (replaysessionentity.ReplaySession, error) {
				if replaySessionID != 55 {
					t.Fatalf("replay_session_id=%d want 55", replaySessionID)
				}
				return replaysessionentity.ReplaySession{
					ID:        55,
					DvrID:     1,
					CameraID:  10,
					UserID:    77,
					StartTime: sourceStart,
					EndTime:   sourceEnd,
					Status:    "failed",
					FilePath:  "replays/replay_55.dav",
				}, nil
			},
			listFn: func(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, filter replaysessionrepo.ListFilter) ([]replaysessionentity.ReplaySession, pagination.Meta, error) {
				listCalled = true
				if p.Page != 1 || p.PerPage != 100 {
					t.Fatalf("unexpected pagination: %+v", p)
				}
				if filter.DvrID != 1 || filter.CameraID != 10 || filter.Status != "completed" {
					t.Fatalf("unexpected filter: %+v", filter)
				}
				return []replaysessionentity.ReplaySession{completed}, pagination.Meta{Page: 1, PerPage: 100, Total: 1}, nil
			},
			createFn: func(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, time.Time, time.Time, string) (replaysessionentity.ReplaySession, error) {
				t.Fatal("create should not be called")
				return replaysessionentity.ReplaySession{}, nil
			},
			updateFn: func(context.Context, requestcontext.RequestContext, uint64, string, string) error {
				updateCalled = true
				t.Fatal("update should not be called")
				return nil
			},
			resetFn: func(context.Context, requestcontext.RequestContext, uint64) error {
				resetCalled = true
				t.Fatal("reset should not be called")
				return nil
			},
		},
	}

	out, err := u.RecoverReplaySession(context.Background(), requestcontext.RequestContext{UserID: 77}, 55)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !listCalled {
		t.Fatalf("expected equivalent replay lookup")
	}
	if resetCalled || updateCalled {
		t.Fatalf("resetCalled=%v updateCalled=%v", resetCalled, updateCalled)
	}
	if out.Recovered {
		t.Fatalf("recovered=%v want false", out.Recovered)
	}
	if out.Message != "already_recovered" {
		t.Fatalf("message=%q want already_recovered", out.Message)
	}
	if out.ReplaySession.ID != completed.ID {
		t.Fatalf("replay=%d want %d", out.ReplaySession.ID, completed.ID)
	}
	if out.ReplaySession.Mp4FilePath != completed.Mp4FilePath {
		t.Fatalf("mp4=%q want %q", out.ReplaySession.Mp4FilePath, completed.Mp4FilePath)
	}
}

func TestRecoverReplaySession_ReturnsAlreadyCompleted(t *testing.T) {
	u := Usecase{
		ReplaySessions: replayRecoveryRepoSpy{
			getFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64) (replaysessionentity.ReplaySession, error) {
				return replaysessionentity.ReplaySession{ID: 55, Status: "completed"}, nil
			},
			listFn: func(context.Context, requestcontext.RequestContext, pagination.Pagination, replaysessionrepo.ListFilter) ([]replaysessionentity.ReplaySession, pagination.Meta, error) {
				t.Fatal("list should not be called")
				return nil, pagination.Meta{}, nil
			},
			createFn: func(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, time.Time, time.Time, string) (replaysessionentity.ReplaySession, error) {
				t.Fatal("create should not be called")
				return replaysessionentity.ReplaySession{}, nil
			},
			updateFn: func(context.Context, requestcontext.RequestContext, uint64, string, string) error {
				t.Fatal("update should not be called")
				return nil
			},
			resetFn: func(context.Context, requestcontext.RequestContext, uint64) error {
				t.Fatal("reset should not be called")
				return nil
			},
		},
		Dvrs:          fakeDvrsRepo{},
		Cameras:       fakeCamerasRepo{},
		Engine:        liveEngineSpy{},
		GlobalTimeout: time.Second,
	}

	out, err := u.RecoverReplaySession(context.Background(), requestcontext.RequestContext{}, 55)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if out.Recovered {
		t.Fatalf("recovered=%v want false", out.Recovered)
	}
	if out.Message != "already_completed" {
		t.Fatalf("message=%q want already_completed", out.Message)
	}
}

func TestGetReplaySession_InvalidArgument(t *testing.T) {
	u := Usecase{ReplaySessions: replayRecoveryRepoSpy{}}
	_, err := u.GetReplaySession(context.Background(), requestcontext.RequestContext{}, 0)
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("err=%v want %v", err, interfaces.ErrInvalidArgument)
	}
}
