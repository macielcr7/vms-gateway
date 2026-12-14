package recordings

import (
	"testing"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func TestParseRecordingType(t *testing.T) {
	if got := parseRecordingType(""); got != recording.RecordingTypeManual {
		t.Fatalf("expected manual, got %q", got)
	}
	if got := parseRecordingType("manual"); got != recording.RecordingTypeManual {
		t.Fatalf("expected manual, got %q", got)
	}
	if got := parseRecordingType("motion"); got != recording.RecordingTypeMotion {
		t.Fatalf("expected motion, got %q", got)
	}
	if got := parseRecordingType("scheduled"); got != recording.RecordingTypeScheduled {
		t.Fatalf("expected scheduled, got %q", got)
	}
	if got := parseRecordingType("wat"); got != recording.RecordingTypeUnspecified {
		t.Fatalf("expected unspecified, got %q", got)
	}
}

func TestToOpenAPIRecording_PrefersMp4FilePath(t *testing.T) {
	t.Parallel()

	measured := float32(42.75)
	out := toOpenAPIRecording(recording.Recording{
		DurationSeconds:    60,
		Mp4DurationSeconds: &measured,
		ID:                 1,
		DvrID:              2,
		CameraID:           3,
		UserID:             4,
		FilePath:           "recordings/2026/03/14/recording_1.dav",
		Mp4FilePath:        "recordings/2026/03/14/recording_1.mp4",
		Status:             "completed",
		ConversionStatus:   "completed",
	})

	if out.FilePath == nil || *out.FilePath != "recordings/2026/03/14/recording_1.mp4" {
		t.Fatalf("file_path=%v", out.FilePath)
	}
	if out.Mp4FilePath == nil || *out.Mp4FilePath != "recordings/2026/03/14/recording_1.mp4" {
		t.Fatalf("mp4_file_path=%v", out.Mp4FilePath)
	}
	if out.ConversionStatus != openapi.RecordingConversionStatusCompleted {
		t.Fatalf("conversion_status=%v", out.ConversionStatus)
	}
	if out.Mp4DurationSeconds == nil || *out.Mp4DurationSeconds != measured || out.DurationSeconds != 60 {
		t.Fatalf("durations=%+v", out)
	}
}

func TestToOpenAPIRecording_UsesOriginalFilePathWithoutMp4(t *testing.T) {
	t.Parallel()

	out := toOpenAPIRecording(recording.Recording{
		ID:               1,
		DvrID:            2,
		CameraID:         3,
		UserID:           4,
		FilePath:         "recordings/2026/03/14/recording_1.dav",
		Status:           "pending",
		ConversionStatus: "queued",
	})

	if out.FilePath == nil || *out.FilePath != "recordings/2026/03/14/recording_1.dav" {
		t.Fatalf("file_path=%v", out.FilePath)
	}
	if out.Status != openapi.RecordingStatusPending {
		t.Fatalf("status=%v", out.Status)
	}
	if out.ConversionStatus != openapi.RecordingConversionStatusQueued {
		t.Fatalf("conversion_status=%v", out.ConversionStatus)
	}
	if out.Mp4FilePath != nil || out.Mp4DurationSeconds != nil {
		t.Fatalf("unexpected MP4 metadata: %+v", out)
	}
}
