package dashboardsummary

import (
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/service/system/videoperformance"
	"github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func TestPlaybackAvailabilityIsIndependentOfEngine(t *testing.T) {
	now := time.Now().UTC()
	for _, tc := range []struct {
		available, partial bool
		connections        uint64
		status             openapi.VideoPlaybackStatus
	}{
		{true, false, 0, openapi.VideoPlaybackStatusReady},
		{true, true, 4, openapi.VideoPlaybackStatusPartial},
		{false, false, 7, openapi.VideoPlaybackStatusUnavailable},
	} {
		readers := performanceReaders{playback: func() videoperformance.Playback {
			return videoperformance.Playback{Available: tc.available, Partial: tc.partial, Connections: tc.connections, ObservedAt: now}
		}}
		got := performanceForScope(0, readers)
		p := got.Playback
		if got.Status != openapi.VideoPerformanceStatusDisabled || p == nil || p.Status != tc.status || p.Source == nil || *p.Source != openapi.Go2rtc {
			t.Fatal(got)
		}
		if tc.available {
			if p.Connections == nil || *p.Connections != tc.connections || p.ObservedAt == nil || !p.ObservedAt.Equal(now) {
				t.Fatal(p)
			}
		} else if p.Connections != nil || p.ObservedAt != nil {
			t.Fatal("stale playback presented as current", p)
		}
	}
}

func TestPerformanceDoesNotExposeGlobalMetricsToCondominium(t *testing.T) {
	got := performanceForScope(12, performanceReaders{engine: func() videoperformance.Snapshot { panic("global data read in a restricted scope") }, playback: func() videoperformance.Playback { panic("global playback read in a restricted scope") }})
	if got.Status != openapi.VideoPerformanceStatusScoped || got.Playback.Status != openapi.VideoPlaybackStatusScoped || got.Playback.Source != nil || got.Playback.Connections != nil || got.Samples == nil || len(got.Samples) != 0 {
		t.Fatalf("scoped: %+v", got)
	}
	off := performanceForScope(0, performanceReaders{})
	if off.Status != openapi.VideoPerformanceStatusDisabled || off.Samples == nil || len(off.Samples) != 0 {
		t.Fatalf("disabled: %+v", off)
	}
}

func TestPerformanceDistinguishesUnavailableFromZero(t *testing.T) {
	sample := videoperformance.Sample{ObservedAt: time.Now().UTC(), UptimeSeconds: 12, LiveStreams: 16, AwaitingFirstSample: 4,
		QualityFailuresTotal: 7, BatchedWritesTotal: 97, DropsTotal: 6, SendFailuresTotal: 3, PreconfigDropsTotal: 2, BufferBytes: 4096,
		TrimEnabled: true, TrimReleasedTotal: 41, TrimUnchangedTotal: 33, TrimUnsupportedTotal: 1, TrimLastDurationSeconds: 0.003}
	for _, ready := range []bool{true, false} {
		read := func() videoperformance.Snapshot {
			return videoperformance.Snapshot{Available: ready, Samples: []videoperformance.Sample{sample}}
		}
		got := performanceForScope(0, performanceReaders{engine: read})
		if (got.Status == openapi.VideoPerformanceStatusReady) != ready || len(got.Samples) != 1 {
			t.Fatalf("status: %+v", got)
		}
		s := got.Samples[0]
		if !s.ObservedAt.Equal(sample.ObservedAt) || s.UptimeSeconds != 12 || s.LiveStreams != 16 || s.AwaitingFirstSample != 4 || s.QualityFailuresTotal != 7 ||
			s.BatchedWritesTotal != 97 || s.DropsTotal != 6 || s.SendFailuresTotal != 3 || s.PreconfigDropsTotal != 2 || s.BufferBytes != 4096 ||
			!s.TrimEnabled || s.TrimReleasedTotal != 41 || s.TrimUnchangedTotal != 33 || s.TrimUnsupportedTotal != 1 || s.TrimLastDurationSeconds != 0.003 {
			t.Fatalf("sample mismatch: %+v", s)
		}
	}
}
