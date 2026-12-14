package vmsops

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	livestreamsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_stream_session"
	recordingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording"
)

func TestSwitchLiveStream_RestartsLiveWithRequestedStreamType(t *testing.T) {
	renewCalls := 0
	updateStateIDs := []uint64{}
	sessionRepo := liveStreamSessionRepoSpy{
		getFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64) (livestreamsessionentity.LiveStreamSession, error) {
			if sessionID != 55 {
				t.Fatalf("sessionID=%d want 55", sessionID)
			}
			return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: 1, CameraID: 10, UserID: 7, StreamID: "camera-1-10"}, nil
		},
		renewFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64, streamID *string, ttlSeconds uint32) (livestreamsessionentity.LiveStreamSession, error) {
			renewCalls++
			if sessionID != 55 {
				t.Fatalf("sessionID=%d want 55", sessionID)
			}
			if streamID == nil || *streamID != "camera-1-10" {
				t.Fatalf("streamID=%v want camera-1-10", streamID)
			}
			if ttlSeconds != 90 {
				t.Fatalf("ttl=%d want 90", ttlSeconds)
			}
			return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: 1, CameraID: 10, UserID: 7, StreamID: *streamID}, nil
		},
		listFn: func(_ context.Context, _ requestcontext.RequestContext, _ pagination.Pagination, filter livestreamsessionrepo.ListFilter) ([]livestreamsessionentity.LiveStreamSession, pagination.Meta, error) {
			if filter.CameraID != 10 || !filter.OnlyActive {
				t.Fatalf("unexpected list filter: %+v", filter)
			}
			return []livestreamsessionentity.LiveStreamSession{
				{ID: 55, DvrID: 1, CameraID: 10, UserID: 7, StreamID: "camera-1-10"},
				{ID: 56, DvrID: 1, CameraID: 10, UserID: 8, StreamID: "camera-1-10"},
			}, pagination.Meta{}, nil
		},
		updateStateFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64, patch livestreamsessionrepo.StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error) {
			updateStateIDs = append(updateStateIDs, sessionID)
			if patch.RequestedStreamType != camera.StreamTypeSub || patch.EffectiveStreamType != camera.StreamTypeSub {
				t.Fatalf("unexpected stream state patch: %+v", patch)
			}
			return livestreamsessionentity.LiveStreamSession{ID: sessionID, DvrID: 1, CameraID: 10, StreamID: "camera-1-10", RequestedStreamType: patch.RequestedStreamType, EffectiveStreamType: patch.EffectiveStreamType}, nil
		},
	}

	startLiveCalled := false
	u := Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, Status: dvr.DvrStatusActive}},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{
			ID:               10,
			DvrID:            1,
			Channel:          4,
			StreamType:       camera.StreamTypeMain,
			Status:           camera.CameraStatusActive,
			StreamingEnabled: true,
		}}},
		LiveStreamSessions: sessionRepo,
		Engine: liveEngineSpy{startLiveFn: func(_ context.Context, _ requestcontext.RequestContext, in interfaces.StartLiveInput) (bool, string, string, error) {
			startLiveCalled = true
			if in.CameraID != 10 || in.Channel != 4 {
				t.Fatalf("unexpected StartLive input: %+v", in)
			}
			if in.StreamType != camera.StreamTypeSub {
				t.Fatalf("streamType=%q want sub", in.StreamType)
			}
			return true, "started", "camera-1-10", nil
		}},
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.SwitchLiveStream(context.Background(), requestcontext.RequestContext{}, 55, 10, camera.StreamTypeSub, "manual")
	if err != nil {
		t.Fatalf("SwitchLiveStream error: %v", err)
	}
	if !startLiveCalled {
		t.Fatalf("expected engine.StartLive")
	}
	if renewCalls != 1 {
		t.Fatalf("renewCalls=%d want 1", renewCalls)
	}
	if !out.Switched || out.Message != "started" {
		t.Fatalf("out=%+v", out)
	}
	if out.RequestedStreamType != camera.StreamTypeSub || out.EffectiveStreamType != camera.StreamTypeSub {
		t.Fatalf("stream types: requested=%q effective=%q", out.RequestedStreamType, out.EffectiveStreamType)
	}
	if out.Session.StreamID != "camera-1-10" {
		t.Fatalf("streamID=%q want camera-1-10", out.Session.StreamID)
	}
	if len(updateStateIDs) != 2 || updateStateIDs[0] != 55 || updateStateIDs[1] != 56 {
		t.Fatalf("updateStateIDs=%+v want [55 56]", updateStateIDs)
	}
}

func TestSwitchLiveStream_ReturnsErrorWhenStatePersistenceFails(t *testing.T) {
	persistErr := errors.New("persist failed")
	startedStreamTypes := []camera.StreamType{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	u := Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, Status: dvr.DvrStatusActive}},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{
			ID:               10,
			DvrID:            1,
			Channel:          4,
			StreamType:       camera.StreamTypeMain,
			Status:           camera.CameraStatusActive,
			StreamingEnabled: true,
		}}},
		LiveStreamSessions: liveStreamSessionRepoSpy{
			getFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64) (livestreamsessionentity.LiveStreamSession, error) {
				return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: 1, CameraID: 10, UserID: 7, StreamID: "camera-1-10"}, nil
			},
			renewFn: func(_ context.Context, _ requestcontext.RequestContext, sessionID uint64, streamID *string, _ uint32) (livestreamsessionentity.LiveStreamSession, error) {
				return livestreamsessionentity.LiveStreamSession{ID: sessionID, DvrID: 1, CameraID: 10, UserID: 7, StreamID: *streamID}, nil
			},
			listFn: func(_ context.Context, _ requestcontext.RequestContext, _ pagination.Pagination, _ livestreamsessionrepo.ListFilter) ([]livestreamsessionentity.LiveStreamSession, pagination.Meta, error) {
				return []livestreamsessionentity.LiveStreamSession{{ID: 55, DvrID: 1, CameraID: 10, StreamID: "camera-1-10"}}, pagination.Meta{Total: 1}, nil
			},
			updateStateFn: func(context.Context, requestcontext.RequestContext, uint64, livestreamsessionrepo.StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error) {
				cancel()
				return livestreamsessionentity.LiveStreamSession{}, persistErr
			},
		},
		Engine: liveEngineSpy{startLiveFn: func(ctx context.Context, _ requestcontext.RequestContext, in interfaces.StartLiveInput) (bool, string, string, error) {
			startedStreamTypes = append(startedStreamTypes, in.StreamType)
			if len(startedStreamTypes) == 2 && ctx.Err() != nil {
				t.Fatalf("rollback context should not inherit failed request cancellation: %v", ctx.Err())
			}
			return true, "started", "camera-1-10", nil
		}},
		GlobalTimeout:               time.Second,
		LiveStreamSessionTTLSeconds: 90,
	}

	out, err := u.SwitchLiveStream(ctx, requestcontext.RequestContext{}, 55, 10, camera.StreamTypeSub, "manual")
	if !errors.Is(err, persistErr) {
		t.Fatalf("err=%v want %v", err, persistErr)
	}
	if out.Switched {
		t.Fatalf("did not expect switched success when persistence fails")
	}
	if len(startedStreamTypes) != 2 || startedStreamTypes[0] != camera.StreamTypeSub || startedStreamTypes[1] != camera.StreamTypeMain {
		t.Fatalf("startedStreamTypes=%+v want [sub main]", startedStreamTypes)
	}
}

func TestSwitchLiveStream_RejectsCameraMismatch(t *testing.T) {
	startLiveCalled := false
	u := Usecase{
		Dvrs:    fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, Status: dvr.DvrStatusActive}},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{ID: 10, DvrID: 1, Status: camera.CameraStatusActive, StreamingEnabled: true}}},
		LiveStreamSessions: liveStreamSessionRepoSpy{
			getFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64) (livestreamsessionentity.LiveStreamSession, error) {
				return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: 1, CameraID: 11}, nil
			},
		},
		Engine: liveEngineSpy{startLiveFn: func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (bool, string, string, error) {
			startLiveCalled = true
			return true, "", "", nil
		}},
		GlobalTimeout: time.Second,
	}

	out, err := u.SwitchLiveStream(context.Background(), requestcontext.RequestContext{}, 55, 10, camera.StreamTypeSub, "manual")
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("err=%v want %v", err, interfaces.ErrInvalidArgument)
	}
	if startLiveCalled {
		t.Fatalf("did not expect engine.StartLive")
	}
	if out.Message != "session_camera_mismatch" {
		t.Fatalf("message=%q want session_camera_mismatch", out.Message)
	}
}

func TestSwitchLiveStream_BlocksWhenRecordingIsProcessing(t *testing.T) {
	startLiveCalled := false
	u := Usecase{
		Dvrs: fakeDvrsRepo{dvr: dvr.Dvr{ID: 1, Status: dvr.DvrStatusActive}},
		Cameras: fakeCamerasRepo{cams: []camera.Camera{{
			ID:               10,
			DvrID:            1,
			Channel:          4,
			StreamType:       camera.StreamTypeMain,
			Status:           camera.CameraStatusActive,
			StreamingEnabled: true,
		}}},
		LiveStreamSessions: liveStreamSessionRepoSpy{
			getFn: func(_ context.Context, _ requestcontext.RequestContext, _ uint64) (livestreamsessionentity.LiveStreamSession, error) {
				return livestreamsessionentity.LiveStreamSession{ID: 55, DvrID: 1, CameraID: 10, StreamID: "camera-1-10"}, nil
			},
		},
		Recordings: switchRecordingRepoStub{
			items: []recordingentity.Recording{{ID: 88, CameraID: 10, Status: "processing"}},
		},
		Engine: liveEngineSpy{startLiveFn: func(context.Context, requestcontext.RequestContext, interfaces.StartLiveInput) (bool, string, string, error) {
			startLiveCalled = true
			return true, "", "", nil
		}},
		GlobalTimeout: time.Second,
	}

	out, err := u.SwitchLiveStream(context.Background(), requestcontext.RequestContext{}, 55, 10, camera.StreamTypeSub, "manual")
	if err != nil {
		t.Fatalf("SwitchLiveStream error: %v", err)
	}
	if startLiveCalled {
		t.Fatalf("did not expect engine.StartLive")
	}
	if out.Message != "blocked_by_recording" || out.Switched {
		t.Fatalf("out=%+v", out)
	}
}

type switchRecordingRepoStub struct {
	items []recordingentity.Recording
}

func (s switchRecordingRepoStub) ListRecordings(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, filter recordingrepo.ListFilter) ([]recordingentity.Recording, pagination.Meta, error) {
	if p.Page != 1 || p.PerPage != 1 {
		panic("unexpected pagination")
	}
	if filter.CameraID == 0 || filter.Status != "processing" {
		panic("unexpected filter")
	}
	return s.items, pagination.Meta{}, nil
}

func (switchRecordingRepoStub) CreateRecording(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, recordingentity.RecordingType, time.Time, time.Time, uint32, string) (recordingentity.Recording, error) {
	panic("not used")
}

func (switchRecordingRepoStub) GetRecording(context.Context, requestcontext.RequestContext, uint64) (recordingentity.Recording, error) {
	panic("not used")
}

func (switchRecordingRepoStub) UpdateRecordingStatus(context.Context, requestcontext.RequestContext, uint64, string, string, string, *uint64) error {
	panic("not used")
}

func (switchRecordingRepoStub) SetReplacementRecording(context.Context, requestcontext.RequestContext, uint64, uint64) error {
	panic("not used")
}

func (switchRecordingRepoStub) SetRootRecording(context.Context, requestcontext.RequestContext, uint64, uint64) error {
	panic("not used")
}
