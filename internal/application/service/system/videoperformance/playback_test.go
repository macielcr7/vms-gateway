package videoperformance

import (
	"context"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

type playbackFunc func(context.Context) (uint64, bool, error)

func (f playbackFunc) Read(ctx context.Context) (PlaybackReading, error) {
	n, partial, err := f(ctx)
	return PlaybackReading{Connections: n, Partial: partial}, err
}

func TestPlaybackRefreshAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 14, 13, 0, 0, 0, time.FixedZone("local", -3*3600))
	var fail bool
	m := NewPlayback(playbackFunc(func(context.Context) (uint64, bool, error) {
		if fail {
			return 1, false, errors.New("unavailable")
		}
		return 9, true, nil
	}))
	m.now = func() time.Time { return now }
	m.wait = func(_ context.Context, interval time.Duration) bool {
		if interval != sampleInterval {
			t.Fatal(interval)
		}
		return false
	}
	if !reflect.DeepEqual(m.Snapshot(), Playback{}) {
		t.Fatal("initial snapshot should be unavailable")
	}
	m.Run(t.Context())
	s := m.Snapshot()
	if !s.Available || !s.Partial || s.Connections != 9 || !s.ObservedAt.Equal(now) || s.ObservedAt.Location() != time.UTC {
		t.Fatalf("unexpected snapshot %+v", s)
	}
	now = now.Add(freshnessLimit)
	if !reflect.DeepEqual(m.Snapshot(), Playback{}) {
		t.Fatal("stale count is not current")
	}
	m.Run(t.Context())
	fail = true
	m.Run(t.Context())
	if !reflect.DeepEqual(m.Snapshot(), Playback{}) {
		t.Fatal("failed read should not publish zero as a successful read")
	}
	fail = false
	m.Run(t.Context())
	if !m.Snapshot().Available {
		t.Fatal("did not recover")
	}
	now = now.Add(-time.Millisecond)
	if !reflect.DeepEqual(m.Snapshot(), Playback{}) {
		t.Fatal("future timestamp accepted")
	}
}

func TestPlaybackSingleWorkerAndContext(t *testing.T) {
	var calls atomic.Int32
	blocked := make(chan struct{})
	m := NewPlayback(playbackFunc(func(ctx context.Context) (uint64, bool, error) {
		if calls.Add(1) == 1 {
			return 0, false, nil
		}
		close(blocked)
		<-ctx.Done()
		return 2, false, nil
	}))
	m.wait = func(context.Context, time.Duration) bool { return true }
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); m.Run(ctx) }()
	select {
	case <-blocked:
	case <-time.After(3 * time.Second):
		t.Fatal("second read did not start")
	}
	initial := m.Snapshot()
	if !initial.Available || initial.Connections != 0 || initial.Partial {
		t.Fatal("valid empty sample missing")
	}
	m.Run(ctx)
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not stop")
	}
	if !reflect.DeepEqual(m.Snapshot(), initial) || calls.Load() != 2 {
		t.Fatal("parallel or canceled read changed snapshot")
	}
}

func TestPlaybackCameraIdleStreak(t *testing.T) {
	start := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	idle := CameraReading{HasProducer: true}
	var first PlaybackReading
	first.AddCamera(2, 42, idle)
	previous := first.Snapshot(start, Playback{})
	for _, tc := range []struct {
		name                         string
		count                        CameraReading
		available, partial, preserve bool
	}{
		{"idle", idle, true, false, true},
		{"playing", CameraReading{Connections: 2, HasProducer: true}, true, false, false},
		{"partial positive", CameraReading{Connections: 1, HasProducer: true, Partial: true}, true, true, false},
		{"unknown consumers", CameraReading{HasProducer: true, Partial: true}, false, false, false},
		{"no producer", CameraReading{}, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var r PlaybackReading
			r.AddCamera(2, 42, tc.count)
			r.AddCamera(3, 42, CameraReading{Partial: true})
			next := r.Snapshot(start.Add(sampleInterval), previous)
			got := next.Camera(2, 42)
			if got.Available != tc.available || got.Partial != tc.partial || got.Connections != tc.count.Connections ||
				!got.WithoutViewersSince.IsZero() != tc.preserve {
				t.Fatalf("unexpected camera %+v", got)
			}
			if next.Camera(3, 42).Available || !next.Partial {
				t.Fatal("another route's partial result leaked")
			}
			resumedAt := start.Add(2 * sampleInterval)
			resumed := first.Snapshot(resumedAt, next)
			want := resumedAt
			if tc.preserve {
				want = start
			}
			if resumed.Camera(2, 42).WithoutViewersSince != want || previous.Camera(2, 42).WithoutViewersSince != start {
				t.Fatal("lost streak or previous snapshot was modified")
			}
		})
	}
	missing := PlaybackReading{}.Snapshot(start.Add(sampleInterval), previous)
	if missing.Camera(2, 42).Available || len(missing.cameras) != 0 {
		t.Fatal("retained route after removal")
	}
	for _, tc := range []struct {
		now  time.Time
		prev Playback
	}{
		{start.Add(2 * sampleInterval), missing},
		{start.Add(2 * sampleInterval), previous},
		{start.Add(-time.Second), previous},
		{start.Add(sampleInterval), Playback{}},
	} {
		if first.Snapshot(tc.now, tc.prev).Camera(2, 42).WithoutViewersSince != tc.now {
			t.Fatal("unobserved interval was counted as idle")
		}
	}
}

func TestPlaybackBoundsAndDuplicateCamera(t *testing.T) {
	var r PlaybackReading
	one := CameraReading{HasProducer: true, Connections: 1}
	for id := uint64(1); id <= MaxPlaybackCameras; id++ {
		if !r.AddCamera(1, id, one) || r.AddCamera(1, id, one) {
			t.Fatal(id)
		}
	}
	if r.AddCamera(2, 1, one) || r.Connections != MaxPlaybackCameras || len(r.cameras) != MaxPlaybackCameras {
		t.Fatal("duplicate or oversized reading changed totals")
	}
}
