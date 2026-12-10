package vmsops

import (
	"context"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
)

func TestStartRecordings_Unavailable(t *testing.T) {
	_, err := (Usecase{}).StartRecordings(context.Background(), requestcontext.RequestContext{}, 1, 1, []StartRecordingsItem{
		{CameraID: 1, Seconds: 1, RecordingType: recording.RecordingTypeMotion},
	}, time.Now())
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable")
	}
}
