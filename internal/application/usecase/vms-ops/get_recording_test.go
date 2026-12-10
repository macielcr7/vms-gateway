package vmsops

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	recordingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
)

func TestGetRecording_Unavailable(t *testing.T) {
	_, err := (Usecase{}).GetRecording(context.Background(), requestcontext.RequestContext{}, 1)
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestGetRecording_InvalidArgument(t *testing.T) {
	u := Usecase{Recordings: &recordingStatusRepoSpy{}}
	_, err := u.GetRecording(context.Background(), requestcontext.RequestContext{}, 0)
	if err != interfaces.ErrInvalidArgument {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestGetRecording_Success(t *testing.T) {
	u := Usecase{Recordings: &recordingStatusRepoSpy{
		recordings: map[uint64]recordingentity.Recording{
			77: {ID: 77, DvrID: 10, CameraID: 20, RootRecordingID: 77},
		},
	}}

	got, err := u.GetRecording(context.Background(), requestcontext.RequestContext{}, 77)
	if err != nil {
		t.Fatalf("GetRecording error: %v", err)
	}
	if got.ID != 77 || got.RootRecordingID != 77 {
		t.Fatalf("got=%+v", got)
	}
}
