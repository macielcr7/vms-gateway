package vmsops

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	livestreamsessionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/live_stream_session"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	livestreamsessionrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/live_stream_session"
)

type desiredLiveDvrsRepoStub struct {
	listPageByNumber map[uint32][]dvr.Dvr
	listMetaByNumber map[uint32]pagination.Meta
	runtimeByDvrID   map[uint64]dvr.Dvr
}

func (s desiredLiveDvrsRepoStub) ListDvrs(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, _ dvr.DvrStatus, _ string) ([]dvr.Dvr, pagination.Meta, error) {
	return s.listPageByNumber[p.Page], s.listMetaByNumber[p.Page], nil
}

func (s desiredLiveDvrsRepoStub) GetDvr(context.Context, requestcontext.RequestContext, uint64) (dvr.Dvr, error) {
	panic("not used")
}

func (s desiredLiveDvrsRepoStub) CreateDvr(context.Context, requestcontext.RequestContext, dvr.Dvr, string) (dvr.Dvr, error) {
	panic("not used")
}

func (s desiredLiveDvrsRepoStub) UpdateDvr(context.Context, requestcontext.RequestContext, uint64, dvr.DvrPatch) (dvr.Dvr, error) {
	panic("not used")
}

func (s desiredLiveDvrsRepoStub) DeleteDvr(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("not used")
}

func (s desiredLiveDvrsRepoStub) GetDvrRuntime(_ context.Context, _ requestcontext.RequestContext, dvrID uint64) (dvr.Dvr, error) {
	return s.runtimeByDvrID[dvrID], nil
}

type desiredLiveCamerasRepoStub struct {
	camerasByDvrID map[uint64][]camera.Camera
}

func (s desiredLiveCamerasRepoStub) ListCameras(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, camera.CameraStatus, uint32) ([]camera.Camera, pagination.Meta, error) {
	panic("not used")
}

func (s desiredLiveCamerasRepoStub) GetCamera(context.Context, requestcontext.RequestContext, uint64) (camera.Camera, error) {
	panic("not used")
}

func (s desiredLiveCamerasRepoStub) CreateCamera(context.Context, requestcontext.RequestContext, camera.Camera) (camera.Camera, error) {
	panic("not used")
}

func (s desiredLiveCamerasRepoStub) UpdateCamera(context.Context, requestcontext.RequestContext, uint64, camera.CameraPatch) (camera.Camera, error) {
	panic("not used")
}

func (s desiredLiveCamerasRepoStub) DeleteCamera(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("not used")
}

func (s desiredLiveCamerasRepoStub) ListCamerasByDvr(_ context.Context, _ requestcontext.RequestContext, dvrID uint64) ([]camera.Camera, error) {
	return s.camerasByDvrID[dvrID], nil
}

type desiredLiveSessionsRepoStub struct {
	activeByDVR        map[uint64][]livestreamsessionentity.LiveStreamSession
	listCalls          *[]livestreamsessionrepo.ListFilter
	total              uint64
	sessionsByCameraID map[uint64][]livestreamsessionentity.LiveStreamSession
}

func (s desiredLiveSessionsRepoStub) CreateLiveStreamSession(context.Context, requestcontext.RequestContext, uint64, uint64, uint64, string, uint32) (livestreamsessionentity.LiveStreamSession, error) {
	panic("not used")
}

func (s desiredLiveSessionsRepoStub) ListLiveStreamSessions(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, filter livestreamsessionrepo.ListFilter) ([]livestreamsessionentity.LiveStreamSession, pagination.Meta, error) {
	if !filter.OnlyActive {
		panic("must exclude inactive sessions")
	}
	if s.listCalls != nil {
		*s.listCalls = append(*s.listCalls, filter)
	}
	if filter.CameraID == 0 {
		return s.activeByDVR[filter.DvrID], pagination.Meta{Total: s.total}, nil
	}
	var sessions []livestreamsessionentity.LiveStreamSession
	for _, session := range s.sessionsByCameraID[filter.CameraID] {
		if filter.DvrID == 0 || session.DvrID == filter.DvrID {
			sessions = append(sessions, session)
		}
	}
	total := uint64(len(sessions))
	start := min(uint64(p.Page-1)*uint64(p.PerPage), total)
	return sessions[start:min(start+uint64(p.PerPage), total)], pagination.Meta{Total: total}, nil
}

func (s desiredLiveSessionsRepoStub) GetLiveStreamSession(context.Context, requestcontext.RequestContext, uint64) (livestreamsessionentity.LiveStreamSession, error) {
	panic("not used")
}

func (s desiredLiveSessionsRepoStub) RenewLiveStreamSession(context.Context, requestcontext.RequestContext, uint64, *string, uint32) (livestreamsessionentity.LiveStreamSession, error) {
	panic("not used")
}

func (s desiredLiveSessionsRepoStub) UpdateLiveStreamSessionStreamState(context.Context, requestcontext.RequestContext, uint64, livestreamsessionrepo.StreamStatePatch) (livestreamsessionentity.LiveStreamSession, error) {
	panic("not used")
}

func (s desiredLiveSessionsRepoStub) DeleteLiveStreamSession(context.Context, requestcontext.RequestContext, uint64) (livestreamsessionentity.DeleteResult, error) {
	panic("not used")
}

func (s desiredLiveSessionsRepoStub) CountActiveLiveStreamSessionsByCamera(context.Context, requestcontext.RequestContext, uint64) (uint32, error) {
	panic("camera-only count includes sessions from a previous DVR")
}

func (s desiredLiveSessionsRepoStub) ListExpiredLiveStreamSessions(context.Context, requestcontext.RequestContext, uint32) ([]livestreamsessionentity.LiveStreamSession, error) {
	panic("not used")
}

func TestListDesiredLiveDvrs_FiltersAndSortsDesiredCameras(t *testing.T) {
	u := Usecase{
		Dvrs: desiredLiveDvrsRepoStub{
			listPageByNumber: map[uint32][]dvr.Dvr{
				1: {
					{ID: 2, Status: dvr.DvrStatusActive},
					{ID: 1, Status: dvr.DvrStatusActive},
					{ID: 3, Status: dvr.DvrStatusOffline},
				},
			},
			listMetaByNumber: map[uint32]pagination.Meta{
				1: {Page: 1, PerPage: 100, Total: 3},
			},
			runtimeByDvrID: map[uint64]dvr.Dvr{
				1: {ID: 1, IPAddress: "10.0.0.1", Port: 37777, Username: "u1", Password: "p1", Manufacturer: "dahua"},
				2: {ID: 2, IPAddress: "10.0.0.2", Port: 37777, Username: "u2", Password: "p2", Manufacturer: "dahua"},
			},
		},
		Cameras: desiredLiveCamerasRepoStub{
			camerasByDvrID: map[uint64][]camera.Camera{
				1: {
					{ID: 11, DvrID: 1, Channel: 2, StreamType: camera.StreamTypeSub, Status: camera.CameraStatusActive, StreamingEnabled: true, ContinuousStreamEnabled: false},
					{ID: 10, DvrID: 1, Channel: 1, StreamType: camera.StreamTypeMain, Status: camera.CameraStatusActive, StreamingEnabled: true, ContinuousStreamEnabled: true},
					{ID: 12, DvrID: 1, Channel: 3, StreamType: camera.StreamTypeMain, Status: camera.CameraStatusInactive, StreamingEnabled: true, ContinuousStreamEnabled: true},
				},
				2: {
					{ID: 20, DvrID: 2, Channel: 1, StreamType: camera.StreamTypeMain, Status: camera.CameraStatusError, StreamingEnabled: true, ContinuousStreamEnabled: false},
					{ID: 21, DvrID: 2, Channel: 2, StreamType: camera.StreamTypeMain, Status: camera.CameraStatusActive, StreamingEnabled: false, ContinuousStreamEnabled: true},
				},
			},
		},
		LiveStreamSessions: desiredLiveSessionsRepoStub{
			activeByDVR: map[uint64][]livestreamsessionentity.LiveStreamSession{
				1: {{ID: 1, DvrID: 1, CameraID: 11}, {ID: 2, DvrID: 1, CameraID: 11}, {ID: 3, DvrID: 1, CameraID: 11}},
				2: {{ID: 99, DvrID: 2, CameraID: 20, EffectiveStreamType: camera.StreamTypeSub}},
			},
		},
		GlobalTimeout: time.Second,
	}

	out, err := u.ListDesiredLiveDvrs(context.Background(), requestcontext.RequestContext{})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("len(out)=%d want 2", len(out))
	}
	if out[0].Dvr.ID != 1 || out[1].Dvr.ID != 2 {
		t.Fatalf("unexpected dvr ordering: %+v", []uint64{out[0].Dvr.ID, out[1].Dvr.ID})
	}

	first := out[0].Cameras
	if len(first) != 2 {
		t.Fatalf("len(first)=%d want 2", len(first))
	}
	if first[0].CameraID != 11 || first[0].ActiveLiveSessionCount != 3 {
		t.Fatalf("first[0]=%+v", first[0])
	}
	if first[0].ContinuousStreamEnabled {
		t.Fatalf("first[0] should be viewer-driven only")
	}
	if first[0].StreamType != 2 {
		t.Fatalf("first[0].stream_type=%d want 2", first[0].StreamType)
	}
	if first[1].CameraID != 10 || !first[1].ContinuousStreamEnabled {
		t.Fatalf("first[1]=%+v", first[1])
	}
	if first[1].ActiveLiveSessionCount != 0 {
		t.Fatalf("first[1].active_live_session_count=%d want 0", first[1].ActiveLiveSessionCount)
	}

	second := out[1].Cameras
	if len(second) != 1 || second[0].CameraID != 20 {
		t.Fatalf("second=%+v", second)
	}
	if second[0].ActiveLiveSessionCount != 1 {
		t.Fatalf("second[0].active_live_session_count=%d want 1", second[0].ActiveLiveSessionCount)
	}
	if second[0].StreamType != 2 {
		t.Fatalf("second[0].stream_type=%d want 2", second[0].StreamType)
	}
}

func TestDesiredLiveViewersUsesOneReadAndFirstExplicitProfile(t *testing.T) {
	var calls []livestreamsessionrepo.ListFilter
	cams := make([]camera.Camera, 64)
	for i := range cams {
		cams[i] = camera.Camera{ID: uint64(i + 1), DvrID: 7, Status: camera.CameraStatusActive, StreamingEnabled: true}
	}
	uc := Usecase{LiveStreamSessions: desiredLiveSessionsRepoStub{listCalls: &calls, activeByDVR: map[uint64][]livestreamsessionentity.LiveStreamSession{
		7: {
			{ID: 4, DvrID: 7, CameraID: 6},
			{ID: 3, DvrID: 7, CameraID: 6, EffectiveStreamType: camera.StreamTypeSub, RequestedStreamType: camera.StreamTypeMain},
			{ID: 2, DvrID: 7, CameraID: 6, EffectiveStreamType: camera.StreamTypeMain},
			{ID: 1, DvrID: 8, CameraID: 13, EffectiveStreamType: camera.StreamTypeSub},
		},
	}}}
	v, err := uc.desiredLiveViewers(t.Context(), requestcontext.RequestContext{}, 7, cams)
	if err != nil || len(calls) != 1 || calls[0].DvrID != 7 || len(v) != 1 || v[6].count != 3 || v[6].profile != camera.StreamTypeSub {
		t.Fatalf("calls=%v viewers=%v err=%v", calls, v, err)
	}
}

func TestDesiredLiveViewersDoesNotTreatTruncatedPageAsIdle(t *testing.T) {
	cams := []camera.Camera{{ID: 30, DvrID: 7, Status: camera.CameraStatusActive, StreamingEnabled: true}}
	for _, n := range []int{0, 100} {
		uc := Usecase{LiveStreamSessions: desiredLiveSessionsRepoStub{total: 101, activeByDVR: map[uint64][]livestreamsessionentity.LiveStreamSession{7: make([]livestreamsessionentity.LiveStreamSession, n)},
			sessionsByCameraID: map[uint64][]livestreamsessionentity.LiveStreamSession{30: {{ID: 1, DvrID: 7, CameraID: 30, RequestedStreamType: camera.StreamTypeSub}}},
		}}
		v, err := uc.desiredLiveViewers(t.Context(), requestcontext.RequestContext{}, 7, cams)
		if err != nil || v[30].count != 1 || v[30].profile != camera.StreamTypeSub {
			t.Fatalf("viewers=%v err=%v", v, err)
		}
	}
}

func TestDesiredLiveViewersFallbackExcludesSessionsFromPreviousDVR(t *testing.T) {
	cams := []camera.Camera{
		{ID: 30, DvrID: 7, Status: camera.CameraStatusActive, StreamingEnabled: true},
		{ID: 31, DvrID: 7, Status: camera.CameraStatusActive, StreamingEnabled: true},
	}
	sessions := []livestreamsessionentity.LiveStreamSession{
		{ID: 102, DvrID: 8, CameraID: 30, EffectiveStreamType: camera.StreamTypeMain},
	}
	for id := uint64(101); id > 1; id-- {
		sessions = append(sessions, livestreamsessionentity.LiveStreamSession{ID: id, DvrID: 7, CameraID: 30})
	}
	sessions = append(sessions, livestreamsessionentity.LiveStreamSession{ID: 1, DvrID: 7, CameraID: 30, EffectiveStreamType: camera.StreamTypeSub})
	uc := Usecase{LiveStreamSessions: desiredLiveSessionsRepoStub{
		total:       101,
		activeByDVR: map[uint64][]livestreamsessionentity.LiveStreamSession{7: sessions[1:101]},
		sessionsByCameraID: map[uint64][]livestreamsessionentity.LiveStreamSession{
			30: sessions,
			31: {{ID: 103, DvrID: 8, CameraID: 31, EffectiveStreamType: camera.StreamTypeMain}},
		},
	}}
	v, err := uc.desiredLiveViewers(t.Context(), requestcontext.RequestContext{}, 7, cams)
	if err != nil || len(v) != 1 || v[30].count != 101 || v[30].profile != camera.StreamTypeSub {
		t.Fatalf("viewers=%v err=%v", v, err)
	}
}

func TestDesiredLiveViewersSkipsExcludedDVR(t *testing.T) {
	var calls []livestreamsessionrepo.ListFilter
	uc := Usecase{
		AutomaticDVRIDs:    map[uint64]bool{7: true},
		Dvrs:               desiredLiveDvrsRepoStub{listPageByNumber: map[uint32][]dvr.Dvr{1: {{ID: 8, Status: dvr.DvrStatusActive}}}},
		Cameras:            desiredLiveCamerasRepoStub{camerasByDvrID: map[uint64][]camera.Camera{8: {{ID: 9, DvrID: 8, Status: camera.CameraStatusActive, StreamingEnabled: true, ContinuousStreamEnabled: true}}}},
		LiveStreamSessions: desiredLiveSessionsRepoStub{listCalls: &calls}, GlobalTimeout: time.Second,
	}
	out, err := uc.ListDesiredLiveDvrs(t.Context(), requestcontext.RequestContext{})
	if err != nil || len(out) > 0 || len(calls) > 0 {
		t.Fatalf("unexpected excluded DVR calls %v err=%v", calls, err)
	}
}
