package videoperformance

import (
	"context"
	"sync"
	"time"
)

const MaxPlaybackCameras = 4096

type cameraKey struct {
	dvrID, cameraID uint64
}

// CameraReading contains only counts and classification flags, never player
// identifiers, source URLs or transport details.
type CameraReading struct {
	Connections uint64
	Partial     bool
	HasProducer bool
}

// PlaybackReading is one response from the configured go2rtc instance.
type PlaybackReading struct {
	Connections uint64
	Partial     bool
	cameras     map[cameraKey]CameraReading
}

// AddCamera rejects duplicate routes and bounds the size of each reading.
func (r *PlaybackReading) AddCamera(dvrID, cameraID uint64, count CameraReading) bool {
	if dvrID == 0 || cameraID == 0 || len(r.cameras) >= MaxPlaybackCameras {
		return false
	}
	key := cameraKey{dvrID, cameraID}
	if _, exists := r.cameras[key]; exists {
		return false
	}
	if r.cameras == nil {
		r.cameras = make(map[cameraKey]CameraReading)
	}
	r.cameras[key] = count
	r.Connections += count.Connections
	r.Partial = r.Partial || count.Partial
	return true
}

// CameraPlayback describes the entire camera across all playback sessions.
type CameraPlayback struct {
	Available           bool
	Connections         uint64
	Partial             bool
	WithoutViewersSince time.Time
}

// Playback is an aggregate of client connections, not individual people.
// Partial means Connections is a lower bound for the inspected streams.
type Playback struct {
	Available   bool
	Partial     bool
	Connections uint64
	ObservedAt  time.Time
	cameras     map[cameraKey]CameraPlayback
}

// Camera returns only a value for the requested DVR/camera pair. Snapshots
// retain no previous routes and never expose their backing map.
func (p Playback) Camera(dvrID, cameraID uint64) CameraPlayback {
	return p.cameras[cameraKey{dvrID, cameraID}]
}

type PlaybackSource interface {
	Read(context.Context) (PlaybackReading, error)
}

// PlaybackMonitor runs independently of Engine sampling so a slow or offline
// go2rtc cannot delay the Engine history or a dashboard request.
type PlaybackMonitor struct {
	source PlaybackSource
	now    func() time.Time
	wait   func(context.Context, time.Duration) bool

	mu      sync.RWMutex
	running bool
	latest  Playback
}

func NewPlayback(source PlaybackSource) *PlaybackMonitor {
	return &PlaybackMonitor{source: source, now: time.Now, wait: waitForInterval}
}

func (m *PlaybackMonitor) Run(ctx context.Context) {
	m.mu.Lock()
	if m.source == nil || m.running {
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
		reading, err := m.source.Read(ctx)
		if ctx.Err() != nil {
			return
		}
		var latest Playback
		if err == nil {
			// Build outside the lock. Published maps are immutable, so even a
			// page containing many sessions can use a single consistent snapshot.
			latest = reading.Snapshot(m.now().UTC(), m.Snapshot())
		}
		m.mu.Lock()
		m.latest = latest
		m.mu.Unlock()
		if !m.wait(ctx, sampleInterval) {
			return
		}
	}
}

// Snapshot carries the zero streak only across consecutive, fresh and
// unambiguous observations of the same camera. A missing route is unknown.
func (r PlaybackReading) Snapshot(now time.Time, previous Playback) Playback {
	if gap := now.Sub(previous.ObservedAt); !previous.Available || gap < 0 || gap >= 2*sampleInterval {
		previous = Playback{}
	}
	p := Playback{
		Available: true, Connections: r.Connections, Partial: r.Partial, ObservedAt: now,
		cameras: make(map[cameraKey]CameraPlayback, len(r.cameras)),
	}
	for key, observed := range r.cameras {
		partial := observed.Partial || !observed.HasProducer
		if partial && observed.Connections == 0 {
			continue
		}
		current := CameraPlayback{Available: true, Connections: observed.Connections, Partial: partial}
		if current.Connections == 0 {
			current.WithoutViewersSince = now
			if since := previous.cameras[key].WithoutViewersSince; !since.IsZero() {
				current.WithoutViewersSince = since
			}
		}
		p.cameras[key] = current
	}
	return p
}

func (m *PlaybackMonitor) Snapshot() Playback {
	m.mu.RLock()
	defer m.mu.RUnlock()
	age := m.now().Sub(m.latest.ObservedAt)
	if !m.latest.Available || age < 0 || age >= freshnessLimit {
		return Playback{}
	}
	return m.latest
}
