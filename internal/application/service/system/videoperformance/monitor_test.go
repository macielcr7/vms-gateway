package videoperformance

import (
	"context"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type sourceFunc func(context.Context) (Sample, error)

func (f sourceFunc) Read(ctx context.Context) (Sample, error) { return f(ctx) }

func TestCollectPreservesGapsAndSnapshotIsIndependent(t *testing.T) {
	clock := time.Date(2026, 12, 14, 12, 0, 0, 0, time.FixedZone("local", -3*60*60))
	current := Sample{ObservedAt: clock.Add(-time.Hour), UptimeSeconds: 100, LiveStreams: 9, BufferBytes: 42}
	var readErr error
	monitor := New(sourceFunc(func(context.Context) (Sample, error) { return current, readErr }))
	monitor.now = func() time.Time { return clock }

	if snapshot := monitor.Snapshot(); snapshot.Available || snapshot.Samples == nil || len(snapshot.Samples) != 0 {
		t.Fatalf("unexpected initial snapshot: %+v", snapshot)
	}
	monitor.collect(t.Context())
	first := monitor.Snapshot()
	if !first.Available || len(first.Samples) != 1 || !first.Samples[0].ObservedAt.Equal(clock) ||
		first.Samples[0].ObservedAt.Location() != time.UTC || first.Samples[0].LiveStreams != 9 ||
		first.Samples[0].BufferBytes != 42 {
		t.Fatalf("unexpected first snapshot: %+v", first)
	}

	clock = clock.Add(10 * time.Second)
	readErr = errors.New("unavailable")
	monitor.collect(t.Context())
	if snapshot := monitor.Snapshot(); snapshot.Available || len(snapshot.Samples) != 1 {
		t.Fatalf("failed read must leave a gap and mark unavailable: %+v", snapshot)
	}
	clock = clock.Add(10 * time.Second)
	readErr = nil
	current.UptimeSeconds += 20
	current.LiveStreams = 4
	monitor.collect(t.Context())
	snapshot := monitor.Snapshot()
	if !snapshot.Available || len(snapshot.Samples) != 2 || snapshot.Samples[1].LiveStreams != 4 ||
		snapshot.Samples[1].ObservedAt.Sub(snapshot.Samples[0].ObservedAt) != 20*time.Second {
		t.Fatalf("unexpected recovered snapshot: %+v", snapshot)
	}
	snapshot.Samples[0].LiveStreams = 100
	if monitor.Snapshot().Samples[0].LiveStreams != 9 {
		t.Fatal("snapshot caller changed monitor history")
	}
}

func TestHistoryBoundAndAvailability(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	start := clock
	var count uint64
	monitor := New(sourceFunc(func(context.Context) (Sample, error) {
		count++
		return Sample{UptimeSeconds: float64(count), BatchedWritesTotal: count}, nil
	}))
	monitor.now = func() time.Time { return clock }
	for i := 0; i < 95; i++ {
		monitor.collect(t.Context())
		clock = clock.Add(10 * time.Second)
	}
	last := clock.Add(-10 * time.Second)
	snapshot := monitor.Snapshot()
	if !snapshot.Available || len(snapshot.Samples) != maxSamples ||
		!snapshot.Samples[0].ObservedAt.Equal(start.Add(50*time.Second)) ||
		!snapshot.Samples[len(snapshot.Samples)-1].ObservedAt.Equal(last) {
		t.Fatalf("history bound or order is wrong: %+v", snapshot)
	}
	clock = last.Add(freshnessLimit - time.Nanosecond)
	if !monitor.Snapshot().Available {
		t.Fatal("latest successful read should still be recent")
	}
	clock = last.Add(freshnessLimit)
	if monitor.Snapshot().Available {
		t.Fatal("latest read at the freshness limit should be stale")
	}
	clock = last.Add(historyWindow)
	if snapshot := monitor.Snapshot(); len(snapshot.Samples) != 1 || !snapshot.Samples[0].ObservedAt.Equal(last) {
		t.Fatalf("sample at the history boundary must be included: %+v", snapshot)
	}
	clock = clock.Add(time.Nanosecond)
	if snapshot := monitor.Snapshot(); snapshot.Available || len(snapshot.Samples) != 0 {
		t.Fatalf("expired history must not be returned: %+v", snapshot)
	}
}

func TestRestartDetection(t *testing.T) {
	previous := Sample{
		UptimeSeconds: 100, LiveStreams: 9, AwaitingFirstSample: 3, BufferBytes: 1024,
		QualityFailuresTotal: 2, BatchedWritesTotal: 3, DropsTotal: 4, SendFailuresTotal: 5,
		PreconfigDropsTotal: 6, TrimReleasedTotal: 7, TrimUnchangedTotal: 8, TrimUnsupportedTotal: 9,
	}
	cases := []struct {
		name  string
		reset func(*Sample)
	}{
		{"uptime", func(s *Sample) { s.UptimeSeconds = 0 }},
		{"quality failures", func(s *Sample) { s.QualityFailuresTotal = 0 }},
		{"batched writes", func(s *Sample) { s.BatchedWritesTotal = 0 }},
		{"drops", func(s *Sample) { s.DropsTotal = 0 }},
		{"send failures", func(s *Sample) { s.SendFailuresTotal = 0 }},
		{"preconfig drops", func(s *Sample) { s.PreconfigDropsTotal = 0 }},
		{"trim released", func(s *Sample) { s.TrimReleasedTotal = 0 }},
		{"trim unchanged", func(s *Sample) { s.TrimUnchangedTotal = 0 }},
		{"trim unsupported", func(s *Sample) { s.TrimUnsupportedTotal = 0 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			current := previous
			monitor := New(sourceFunc(func(context.Context) (Sample, error) { return current, nil }))
			monitor.now = func() time.Time { return clock }
			monitor.collect(t.Context())
			clock = clock.Add(10 * time.Second)
			current.UptimeSeconds++
			tc.reset(&current)
			monitor.collect(t.Context())
			snapshot := monitor.Snapshot()
			if !snapshot.Available || len(snapshot.Samples) != 1 || !snapshot.Samples[0].ObservedAt.Equal(clock) {
				t.Fatalf("restart should start a new history: %+v", snapshot)
			}
		})
	}

	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	current := previous
	monitor := New(sourceFunc(func(context.Context) (Sample, error) { return current, nil }))
	monitor.now = func() time.Time { return clock }
	monitor.collect(t.Context())
	clock = clock.Add(10 * time.Second)
	current.UptimeSeconds++
	current.LiveStreams, current.AwaitingFirstSample, current.BufferBytes = 0, 0, 0
	monitor.collect(t.Context())
	if snapshot := monitor.Snapshot(); len(snapshot.Samples) != 2 {
		t.Fatalf("decreasing gauges must not imply a restart: %+v", snapshot)
	}
	clock = clock.Add(-time.Minute)
	monitor.collect(t.Context())
	if snapshot := monitor.Snapshot(); len(snapshot.Samples) != 1 || !snapshot.Samples[0].ObservedAt.Equal(clock) {
		t.Fatalf("clock rollback must not leave samples out of order: %+v", snapshot)
	}
}

func TestInvalidSampleDoesNotReplaceHistory(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	current := Sample{UptimeSeconds: 10}
	monitor := New(sourceFunc(func(context.Context) (Sample, error) { return current, nil }))
	monitor.now = func() time.Time { return clock }
	monitor.collect(t.Context())
	for _, invalid := range []Sample{
		{UptimeSeconds: -1},
		{UptimeSeconds: math.NaN()},
		{UptimeSeconds: math.Inf(1)},
		{UptimeSeconds: 11, TrimLastDurationSeconds: -1},
		{UptimeSeconds: 11, TrimLastDurationSeconds: math.Inf(1)},
		{UptimeSeconds: 11, TrimLastDurationSeconds: math.NaN()},
	} {
		clock = clock.Add(time.Second)
		current = invalid
		monitor.collect(t.Context())
		snapshot := monitor.Snapshot()
		if snapshot.Available || len(snapshot.Samples) != 1 || snapshot.Samples[0].UptimeSeconds != 10 {
			t.Fatalf("invalid sample replaced the last valid sample: %+v", snapshot)
		}
	}
	if snapshot := New(nil).Snapshot(); snapshot.Available || len(snapshot.Samples) != 0 {
		t.Fatalf("nil source should start unavailable: %+v", snapshot)
	}
}

func TestRunCollectsImmediatelyWithoutOverlapOrCatchUp(t *testing.T) {
	started := make(chan int32, 2)
	releaseRead := make(chan struct{}, 1)
	waits := make(chan time.Duration, 1)
	ticks := make(chan struct{}, 1)
	var calls, active, overlaps atomic.Int32
	monitor := New(sourceFunc(func(ctx context.Context) (Sample, error) {
		if active.Add(1) != 1 {
			overlaps.Add(1)
		}
		defer active.Add(-1)
		n := calls.Add(1)
		started <- n
		select {
		case <-releaseRead:
			return Sample{UptimeSeconds: float64(n)}, nil
		case <-ctx.Done():
			return Sample{}, ctx.Err()
		}
	}))
	monitor.wait = func(ctx context.Context, interval time.Duration) bool {
		waits <- interval
		select {
		case <-ticks:
			return true
		case <-ctx.Done():
			return false
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { monitor.Run(ctx); close(done) }()
	if got := receive(t, started); got != 1 {
		t.Fatalf("first read=%d", got)
	}
	duplicateDone := make(chan struct{})
	go func() { monitor.Run(ctx); close(duplicateDone) }()
	receive(t, duplicateDone)
	if calls.Load() != 1 || overlaps.Load() != 0 {
		t.Fatal("a second Run started a concurrent collection")
	}
	releaseRead <- struct{}{}
	if got := receive(t, waits); got != 10*time.Second || calls.Load() != 1 {
		t.Fatalf("expected a full interval after read, got %v and %d calls", got, calls.Load())
	}
	ticks <- struct{}{}
	if got := receive(t, started); got != 2 || overlaps.Load() != 0 {
		t.Fatalf("second read=%d overlaps=%d", got, overlaps.Load())
	}
	cancel()
	receive(t, done)
	if snapshot := monitor.Snapshot(); len(snapshot.Samples) != 1 || snapshot.Samples[0].UptimeSeconds != 1 {
		t.Fatalf("canceled read should not create a sample: %+v", snapshot)
	}
}

func TestConcurrentSamplingAndSnapshots(t *testing.T) {
	var count atomic.Uint64
	started := make(chan struct{})
	var once sync.Once
	monitor := New(sourceFunc(func(context.Context) (Sample, error) {
		value := count.Add(1)
		once.Do(func() { close(started) })
		return Sample{UptimeSeconds: float64(value), BatchedWritesTotal: value}, nil
	}))
	monitor.wait = func(ctx context.Context, _ time.Duration) bool { return ctx.Err() == nil }
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { monitor.Run(ctx); close(done) }()
	receive(t, started)
	var readers sync.WaitGroup
	for i := 0; i < 8; i++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for j := 0; j < 1000; j++ {
				view := monitor.Snapshot()
				if len(view.Samples) > 0 {
					view.Samples[0].LiveStreams++
				}
			}
		}()
	}
	readers.Wait()
	cancel()
	receive(t, done)
	if snapshot := monitor.Snapshot(); len(snapshot.Samples) > maxSamples {
		t.Fatalf("history exceeds limit: %d", len(snapshot.Samples))
	}
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for monitor")
		var zero T
		return zero
	}
}
