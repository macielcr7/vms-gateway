package camera

import (
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func TestToOpenAPICamera_OptionalFields(t *testing.T) {
	created := time.Date(2026, 2, 28, 10, 0, 0, 0, time.FixedZone("X", -3*60*60))

	out := toOpenAPICamera(camera.Camera{
		ID:                      1,
		DvrID:                   2,
		Channel:                 3,
		Name:                    "Cam",
		Description:             "desc",
		Model:                   "model",
		StreamType:              camera.StreamTypeMain,
		Status:                  camera.CameraStatusActive,
		RecordingEnabled:        true,
		StreamingEnabled:        false,
		ContinuousStreamEnabled: true,
		CreatedAt:               created,
	})

	if out.Id != 1 || out.DvrId != 2 || out.Name != "Cam" || out.Status != openapi.CameraStatusActive {
		t.Fatalf("unexpected basic fields: %+v", out)
	}

	if out.Channel == nil || *out.Channel != 3 {
		t.Fatalf("expected channel=3")
	}
	if out.Description == nil || *out.Description != "desc" {
		t.Fatalf("expected description")
	}
	if out.Model == nil || *out.Model != "model" {
		t.Fatalf("expected model")
	}
	if out.StreamType == nil || *out.StreamType != openapi.CameraStreamTypeMain {
		t.Fatalf("expected stream_type=main")
	}

	if out.RecordingEnabled == nil || *out.RecordingEnabled != true {
		t.Fatalf("expected recording_enabled=true")
	}
	if out.StreamingEnabled != nil {
		t.Fatalf("expected streaming_enabled omitted")
	}
	if out.ContinuousStreamEnabled == nil || *out.ContinuousStreamEnabled != true {
		t.Fatalf("expected continuous_stream_enabled=true")
	}

	if out.CreatedAt == nil || out.CreatedAt.Location() != time.UTC {
		t.Fatalf("expected created_at in UTC")
	}
}

func TestToOpenAPICamera_UnspecifiedStreamType_OmitsField(t *testing.T) {
	out := toOpenAPICamera(camera.Camera{
		ID:         1,
		DvrID:      2,
		Channel:    0,
		Name:       "Cam",
		StreamType: camera.StreamTypeUnspecified,
		Status:     camera.CameraStatusActive,
	})
	if out.Channel == nil || *out.Channel != 0 {
		t.Fatalf("expected channel=0")
	}
	if out.StreamType != nil {
		t.Fatalf("expected stream_type omitted")
	}
}
