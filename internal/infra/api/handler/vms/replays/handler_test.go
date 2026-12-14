package replays

import (
	"testing"
	"time"

	replaysession "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/replay_session"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func TestNormalizeReplayStatusForAPI(t *testing.T) {
	t.Parallel()

	cases := map[string]openapi.ReplaySessionStatus{
		"downloading": openapi.ReplaySessionStatusDownloading,
		"completed":   openapi.ReplaySessionStatusCompleted,
		"failed":      openapi.ReplaySessionStatusFailed,
		"other":       openapi.ReplaySessionStatusPending,
	}

	for input, want := range cases {
		if got := normalizeReplayStatusForAPI(input); got != want {
			t.Fatalf("status=%q got=%q want=%q", input, got, want)
		}
	}
}

func TestNormalizeReplayConversionStatusForAPI(t *testing.T) {
	t.Parallel()

	cases := map[string]openapi.ReplaySessionConversionStatus{
		"queued":     openapi.ReplaySessionConversionStatusQueued,
		"converting": openapi.ReplaySessionConversionStatusConverting,
		"completed":  openapi.ReplaySessionConversionStatusCompleted,
		"failed":     openapi.ReplaySessionConversionStatusFailed,
		"skipped":    openapi.ReplaySessionConversionStatusSkipped,
		"other":      openapi.ReplaySessionConversionStatusPending,
	}

	for input, want := range cases {
		if got := normalizeReplayConversionStatusForAPI(input); got != want {
			t.Fatalf("status=%q got=%q want=%q", input, got, want)
		}
	}
}

func TestToOpenAPIReplaySession(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	end := start.Add(5 * time.Minute)
	measured := float32(245.25)
	item := toOpenAPIReplaySession(replaysession.ReplaySession{
		Mp4DurationSeconds: &measured,
		ID:                 7,
		DvrID:              1,
		CameraID:           9,
		UserID:             3,
		StartTime:          start,
		EndTime:            end,
		Status:             "completed",
		FilePath:           "replays/7.dav",
		ConversionStatus:   "completed",
		Mp4FilePath:        "replays/7.mp4",
	})

	if item.Id != 7 || item.DvrId != 1 || item.CameraId != 9 || item.UserId != 3 {
		t.Fatalf("item=%+v", item)
	}
	if item.Mp4DurationSeconds == nil || *item.Mp4DurationSeconds != measured || !item.EndTime.Equal(end) {
		t.Fatalf("unexpected duration: %+v", item)
	}
	if item.FilePath == nil || *item.FilePath != "replays/7.mp4" || item.Mp4FilePath == nil || *item.Mp4FilePath != "replays/7.mp4" {
		t.Fatalf("item=%+v", item)
	}
}

func TestToOpenAPIReplaySession_UsesOriginalFilePathWithoutMp4(t *testing.T) {
	t.Parallel()

	item := toOpenAPIReplaySession(replaysession.ReplaySession{
		ID:       8,
		FilePath: "replays/8.dav",
		Status:   "failed",
	})
	if item.FilePath == nil || *item.FilePath != "replays/8.dav" || item.Mp4DurationSeconds != nil {
		t.Fatalf("item=%+v", item)
	}
}
