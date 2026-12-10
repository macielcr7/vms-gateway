package vmsops

import (
	"context"
	"errors"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	cameraentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	cameragroupentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/camera_group"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	cameragrouprepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/camera_group"
)

type cameraBatchUpdateRepoSpy struct {
	errByCameraID map[uint64]error
	inputs        []struct {
		cameraID uint64
		patch    cameraentity.CameraPatch
	}
}

func (s *cameraBatchUpdateRepoSpy) ListCameras(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, cameraentity.CameraStatus, uint32) ([]cameraentity.Camera, pagination.Meta, error) {
	panic("unexpected call")
}
func (s *cameraBatchUpdateRepoSpy) GetCamera(context.Context, requestcontext.RequestContext, uint64) (cameraentity.Camera, error) {
	panic("unexpected call")
}
func (s *cameraBatchUpdateRepoSpy) CreateCamera(context.Context, requestcontext.RequestContext, cameraentity.Camera) (cameraentity.Camera, error) {
	panic("unexpected call")
}
func (s *cameraBatchUpdateRepoSpy) UpdateCamera(_ context.Context, _ requestcontext.RequestContext, cameraID uint64, patch cameraentity.CameraPatch) (cameraentity.Camera, error) {
	s.inputs = append(s.inputs, struct {
		cameraID uint64
		patch    cameraentity.CameraPatch
	}{cameraID: cameraID, patch: patch})
	if err := s.errByCameraID[cameraID]; err != nil {
		return cameraentity.Camera{}, err
	}
	return cameraentity.Camera{ID: cameraID}, nil
}
func (s *cameraBatchUpdateRepoSpy) DeleteCamera(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("unexpected call")
}
func (s *cameraBatchUpdateRepoSpy) ListCamerasByDvr(context.Context, requestcontext.RequestContext, uint64) ([]cameraentity.Camera, error) {
	panic("unexpected call")
}

type cameraGroupListRepoStub struct {
	items []cameragroupentity.CameraGroup
	err   error
}

func (s cameraGroupListRepoStub) ListCameraGroups(context.Context, requestcontext.RequestContext) ([]cameragroupentity.CameraGroup, error) {
	return s.items, s.err
}
func (s cameraGroupListRepoStub) CreateCameraGroup(context.Context, requestcontext.RequestContext, cameragrouprepo.CreateParams) (cameragroupentity.CameraGroup, error) {
	panic("unexpected call")
}
func (s cameraGroupListRepoStub) UpdateCameraGroup(context.Context, requestcontext.RequestContext, uint64, cameragrouprepo.UpdateParams) (cameragroupentity.CameraGroup, error) {
	panic("unexpected call")
}
func (s cameraGroupListRepoStub) DeleteCameraGroup(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	panic("unexpected call")
}

func TestApplyCameraGroupPatch_Unavailable(t *testing.T) {
	_, err := (Usecase{}).ApplyCameraGroupPatch(context.Background(), requestcontext.RequestContext{}, 7, cameraentity.CameraPatch{RecordingEnabled: boolPtr(true)})
	if !errors.Is(err, interfaces.ErrUnavailable) {
		t.Fatalf("err=%v", err)
	}
}

func TestApplyCameraGroupPatch_RejectsEmptyPatch(t *testing.T) {
	u := Usecase{
		Cameras:      &cameraBatchUpdateRepoSpy{},
		CameraGroups: cameraGroupListRepoStub{},
	}

	_, err := u.ApplyCameraGroupPatch(context.Background(), requestcontext.RequestContext{}, 7, cameraentity.CameraPatch{})
	if !errors.Is(err, interfaces.ErrInvalidArgument) {
		t.Fatalf("err=%v", err)
	}
}

func TestApplyCameraGroupPatch_NotFound(t *testing.T) {
	u := Usecase{
		Cameras:      &cameraBatchUpdateRepoSpy{},
		CameraGroups: cameraGroupListRepoStub{},
	}

	_, err := u.ApplyCameraGroupPatch(context.Background(), requestcontext.RequestContext{}, 7, cameraentity.CameraPatch{StreamingEnabled: boolPtr(false)})
	if !errors.Is(err, interfaces.ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
}

func TestApplyCameraGroupPatch_BestEffort(t *testing.T) {
	repo := &cameraBatchUpdateRepoSpy{
		errByCameraID: map[uint64]error{
			22: errors.New("camera offline"),
		},
	}
	u := Usecase{
		Cameras: repo,
		CameraGroups: cameraGroupListRepoStub{
			items: []cameragroupentity.CameraGroup{
				{
					ID:        7,
					CameraIDs: []uint64{21, 22, 21, 23},
				},
			},
		},
	}

	result, err := u.ApplyCameraGroupPatch(context.Background(), requestcontext.RequestContext{}, 7, cameraentity.CameraPatch{Status: cameraStatusPtr(cameraentity.CameraStatusInactive)})
	if err != nil {
		t.Fatalf("ApplyCameraGroupPatch error: %v", err)
	}
	if result.Total != 3 || result.Updated != 2 || result.Failed != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(repo.inputs) != 3 {
		t.Fatalf("inputs=%d", len(repo.inputs))
	}
	if repo.inputs[0].patch.Status == nil || *repo.inputs[0].patch.Status != cameraentity.CameraStatusInactive {
		t.Fatalf("patch=%+v", repo.inputs[0].patch)
	}
}

func boolPtr(value bool) *bool {
	return &value
}

func cameraStatusPtr(value cameraentity.CameraStatus) *cameraentity.CameraStatus {
	return &value
}
