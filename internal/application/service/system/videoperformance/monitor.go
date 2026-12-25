// Package videoperformance tracks recent metrics from one Engine instance.
package videoperformance

import (
	"context"
	"math"
	"sync"
	"time"
)

const (
	sampleInterval = 10 * time.Second
	freshnessLimit = 30 * time.Second
	historyWindow  = 15 * time.Minute
	maxSamples     = 90
)

// Sample is one observation of an Engine instance.
type Sample struct {
	ObservedAt              time.Time
	UptimeSeconds           float64
	LiveStreams             uint64
	AwaitingFirstSample     uint64
	QualityFailuresTotal    uint64
	BatchedWritesTotal      uint64
	DropsTotal              uint64
	SendFailuresTotal       uint64
	PreconfigDropsTotal     uint64
	BufferBytes             uint64
	TrimEnabled             bool
	TrimReleasedTotal       uint64
	TrimUnchangedTotal      uint64
	TrimUnsupportedTotal    uint64
	TrimLastDurationSeconds float64
}

// Source obtains one complete set of metrics for the same Engine instance.
// Read must honor context cancellation and report incomplete reads as errors.
type Source interface {
	Read(context.Context) (Sample, error)
}

// Snapshot is an independent view of the recent measurements.
// Available requires a successful latest read less than 30 seconds old.
type Snapshot struct {
	Available bool
	Samples   []Sample
}

// Monitor samples a Source and retains its bounded, process-local history.
type Monitor struct {
	source Source
	now    func() time.Time
	wait   func(context.Context, time.Duration) bool

	mu         sync.RWMutex
	samples    []Sample
	lastReadOK bool
	running    bool
}

// New creates a monitor. A nil source remains unavailable.
func New(source Source) *Monitor {
	return &Monitor{source: source, now: time.Now, wait: waitForInterval}
}

// Run collects immediately, then waits 10 seconds after each completed read.
// Only one Run per monitor collects at a time. It returns when ctx is canceled.
func (m *Monitor) Run(ctx context.Context) {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return
	}
	m.running = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.running = false
		m.mu.Unlock()
	}()

	for ctx.Err() == nil {
		m.collect(ctx)
		if !m.wait(ctx, sampleInterval) {
			return
		}
	}
}

// Snapshot returns at most 90 samples from the last 15 minutes, oldest first.
// Failed reads do not create samples. Its slice can be changed by the caller.
func (m *Monitor) Snapshot() Snapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	now := m.now().UTC()

	samples := make([]Sample, 0, len(m.samples))
	cutoff := now.Add(-historyWindow)
	for _, sample := range m.samples {
		if !sample.ObservedAt.Before(cutoff) && !sample.ObservedAt.After(now) {
			samples = append(samples, sample)
		}
	}
	available := false
	if m.lastReadOK && len(m.samples) > 0 {
		latest := m.samples[len(m.samples)-1].ObservedAt
		available = !latest.After(now) && now.Sub(latest) < freshnessLimit
	}
	return Snapshot{Available: available, Samples: samples}
}

func (m *Monitor) collect(ctx context.Context) {
	var sample Sample
	var err error
	if m.source != nil {
		sample, err = m.source.Read(ctx)
	}
	// A source may return a value while cancellation is in flight. Do not
	// publish that value or turn cancellation into a new failed observation.
	if ctx.Err() != nil {
		return
	}
	now := m.now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.source == nil || err != nil || !valid(sample) {
		m.lastReadOK = false
		return
	}

	sample.ObservedAt = now
	if n := len(m.samples); n > 0 && restarted(m.samples[n-1], sample) {
		m.samples = m.samples[:0]
	}
	cutoff := now.Add(-historyWindow)
	first := 0
	for first < len(m.samples) && m.samples[first].ObservedAt.Before(cutoff) {
		first++
	}
	if first > 0 {
		copy(m.samples, m.samples[first:])
		m.samples = m.samples[:len(m.samples)-first]
	}
	if len(m.samples) == maxSamples {
		copy(m.samples, m.samples[1:])
		m.samples = m.samples[:maxSamples-1]
	}
	m.samples = append(m.samples, sample)
	m.lastReadOK = true
}

func valid(sample Sample) bool {
	return finiteNonnegative(sample.UptimeSeconds) && finiteNonnegative(sample.TrimLastDurationSeconds)
}

func finiteNonnegative(value float64) bool {
	return value >= 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func restarted(previous, current Sample) bool {
	return current.ObservedAt.Before(previous.ObservedAt) ||
		current.UptimeSeconds < previous.UptimeSeconds ||
		current.QualityFailuresTotal < previous.QualityFailuresTotal ||
		current.BatchedWritesTotal < previous.BatchedWritesTotal ||
		current.DropsTotal < previous.DropsTotal ||
		current.SendFailuresTotal < previous.SendFailuresTotal ||
		current.PreconfigDropsTotal < previous.PreconfigDropsTotal ||
		current.TrimReleasedTotal < previous.TrimReleasedTotal ||
		current.TrimUnchangedTotal < previous.TrimUnchangedTotal ||
		current.TrimUnsupportedTotal < previous.TrimUnsupportedTotal
}

func waitForInterval(ctx context.Context, interval time.Duration) bool {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
