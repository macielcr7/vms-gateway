package middleware

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/macielcr7/vms-gateway/internal/config"
)

type MediaKind string

const (
	MediaLiveHTTP  MediaKind = "live_http"
	MediaWebSocket MediaKind = "websocket"
	MediaPlayback  MediaKind = "playback"
)

var (
	errMediaIdle     = errors.New("media transfer idle")
	errMediaDraining = errors.New("gateway media draining")
)

type MediaTransferObserver interface {
	MediaTransferActive(kind string, delta int)
	MediaTransferFirstByte(kind string, elapsed time.Duration)
	MediaTransferDone(kind, outcome string, bytes int64)
}

type mediaLimits struct {
	slots chan struct{}
	idle  time.Duration
}

// MediaTransfers tracks per-process transfer capacity and hijacked sockets.
type MediaTransfers struct {
	mu          sync.Mutex
	draining    bool
	drained     chan struct{}
	drainedOnce sync.Once
	active      map[*mediaTransfer]struct{}
	limits      map[MediaKind]mediaLimits
	observer    MediaTransferObserver
}

func NewMediaTransfers(cfg config.Config, observer MediaTransferObserver) *MediaTransfers {
	makeLimit := func(limit, defaultLimit int, idle, defaultIdle time.Duration) mediaLimits {
		if limit <= 0 {
			limit = defaultLimit
		}
		if idle <= 0 {
			idle = defaultIdle
		}
		return mediaLimits{slots: make(chan struct{}, limit), idle: idle}
	}
	return &MediaTransfers{
		active:   make(map[*mediaTransfer]struct{}),
		drained:  make(chan struct{}),
		observer: observer,
		limits: map[MediaKind]mediaLimits{
			MediaLiveHTTP:  makeLimit(cfg.MediaLiveHTTPMaxConcurrent, 64, cfg.MediaHTTPIdleTimeout, 30*time.Second),
			MediaWebSocket: makeLimit(cfg.MediaWebSocketMaxConcurrent, 64, cfg.MediaWebSocketIdleTimeout, 2*time.Minute),
			MediaPlayback:  makeLimit(cfg.MediaPlaybackMaxConcurrent, 32, cfg.MediaHTTPIdleTimeout, 30*time.Second),
		},
	}
}

func (m *MediaTransfers) IsDraining() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.draining
}

func (m *MediaTransfers) BeginDrain() {
	m.mu.Lock()
	m.draining = true
	m.signalDrainedLocked()
	m.mu.Unlock()
}

func (m *MediaTransfers) Wait(ctx context.Context) error {
	select {
	case <-m.drained:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *MediaTransfers) signalDrainedLocked() {
	if m.draining && len(m.active) == 0 {
		m.drainedOnce.Do(func() { close(m.drained) })
	}
}

// CloseActive cancels HTTP transfers and closes upgraded connections.
func (m *MediaTransfers) CloseActive() {
	m.mu.Lock()
	m.draining = true
	m.signalDrainedLocked()
	transfers := make([]*mediaTransfer, 0, len(m.active))
	for t := range m.active {
		transfers = append(transfers, t)
	}
	m.mu.Unlock()
	for _, t := range transfers {
		t.mu.Lock()
		t.abortLocked(errMediaDraining)
		t.mu.Unlock()
	}
}

func (m *MediaTransfers) Wrap(kind MediaKind, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.Serve(kind, w, r, next.ServeHTTP)
	})
}

func (m *MediaTransfers) Serve(kind MediaKind, w http.ResponseWriter, r *http.Request, next http.HandlerFunc) {
	if m == nil {
		next(w, r)
		return
	}
	limits := m.limits[kind]
	m.mu.Lock()
	if m.draining {
		m.mu.Unlock()
		m.reject(kind, "draining", w)
		return
	}
	select {
	case limits.slots <- struct{}{}:
	default:
		m.mu.Unlock()
		m.reject(kind, "saturated", w)
		return
	}
	ctx, cancel := context.WithCancelCause(r.Context())
	start := time.Now()
	t := &mediaTransfer{
		kind: kind, observer: m.observer, writer: w, cancel: cancel,
		start: start, lastProgress: start, idle: limits.idle,
	}
	t.mu.Lock()
	t.timer = time.AfterFunc(t.idle, t.checkIdle)
	t.mu.Unlock()
	m.active[t] = struct{}{}
	m.mu.Unlock()
	if t.observer != nil {
		t.observer.MediaTransferActive(string(kind), 1)
	}
	defer func() {
		panicValue := recover()
		t.finish(ctx, panicValue != nil)
		m.mu.Lock()
		delete(m.active, t)
		<-limits.slots
		m.signalDrainedLocked()
		m.mu.Unlock()
		if panicValue != nil {
			panic(panicValue)
		}
	}()
	next(&mediaTransferWriter{ResponseWriter: w, transfer: t}, r.WithContext(ctx))
}

func (m *MediaTransfers) reject(kind MediaKind, outcome string, w http.ResponseWriter) {
	if m.observer != nil {
		m.observer.MediaTransferDone(string(kind), outcome, 0)
	}
	w.Header().Set("Retry-After", "1")
	WriteError(w, http.StatusServiceUnavailable, "media_busy", "media capacity unavailable", nil)
}

type mediaTransfer struct {
	mu           sync.Mutex
	kind         MediaKind
	observer     MediaTransferObserver
	writer       http.ResponseWriter
	cancel       context.CancelCauseFunc
	timer        *time.Timer
	conn         net.Conn
	start        time.Time
	lastProgress time.Time
	idle         time.Duration
	bytes        int64
	firstByte    bool
	failed       bool
	writeFailed  bool
	stopped      bool
}

func (t *mediaTransfer) progress(egress int, sent bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stopped {
		return
	}
	t.lastProgress = time.Now()
	t.bytes += int64(egress)
	if sent && !t.firstByte {
		t.firstByte = true
		if t.observer != nil {
			t.observer.MediaTransferFirstByte(string(t.kind), t.lastProgress.Sub(t.start))
		}
	}
}

func (t *mediaTransfer) checkIdle() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stopped {
		return
	}
	if remaining := t.idle - time.Since(t.lastProgress); remaining > 0 {
		t.timer.Reset(remaining)
		return
	}
	t.abortLocked(errMediaIdle)
}

func (t *mediaTransfer) abortLocked(cause error) {
	if t.stopped {
		return
	}
	t.stopped = true
	t.timer.Stop()
	t.cancel(cause)
	if t.conn != nil {
		_ = t.conn.Close()
		return
	}
	controller := http.NewResponseController(t.writer)
	now := time.Now()
	_ = controller.SetReadDeadline(now)
	_ = controller.SetWriteDeadline(now)
}

func (t *mediaTransfer) finish(ctx context.Context, aborted bool) {
	t.mu.Lock()
	cause := context.Cause(ctx)
	t.stopped = true
	t.timer.Stop()
	bytes := t.bytes
	failed := t.failed
	writeFailed := t.writeFailed
	t.mu.Unlock()
	t.cancel(nil)
	if t.observer == nil {
		return
	}
	outcome := "completed"
	switch {
	case errors.Is(cause, errMediaDraining):
		outcome = "draining"
	case errors.Is(cause, errMediaIdle):
		outcome = "idle_timeout"
	case cause != nil:
		outcome = "cancelled"
	case aborted || writeFailed:
		outcome = "truncated"
	case failed:
		outcome = "error"
	}
	t.observer.MediaTransferDone(string(t.kind), outcome, bytes)
	t.observer.MediaTransferActive(string(t.kind), -1)
}

type mediaTransferWriter struct {
	http.ResponseWriter
	transfer *mediaTransfer
}

func (w *mediaTransferWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *mediaTransferWriter) WriteHeader(code int) {
	w.ResponseWriter.WriteHeader(code)
	if code >= 200 {
		w.transfer.progress(0, true)
	}
	if code >= 500 {
		w.transfer.mu.Lock()
		w.transfer.failed = true
		w.transfer.mu.Unlock()
	}
}

func (w *mediaTransferWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	if n > 0 {
		w.transfer.progress(n, true)
	}
	if err != nil || n != len(p) {
		w.transfer.mu.Lock()
		w.transfer.writeFailed = true
		w.transfer.mu.Unlock()
	}
	return n, err
}

func (w *mediaTransferWriter) Flush() {
	if http.NewResponseController(w.ResponseWriter).Flush() == nil {
		w.transfer.progress(0, true)
	}
}

func (w *mediaTransferWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err != nil {
		return nil, nil, err
	}
	t := w.transfer
	t.mu.Lock()
	if t.stopped {
		_ = conn.Close()
		t.mu.Unlock()
		return nil, nil, net.ErrClosed
	}
	t.conn = conn
	t.mu.Unlock()
	t.progress(0, false)
	return &mediaTransferConn{Conn: conn, transfer: t}, rw, nil
}

type mediaTransferConn struct {
	net.Conn
	transfer *mediaTransfer
}

func (c *mediaTransferConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.transfer.progress(0, false)
	}
	return n, err
}

func (c *mediaTransferConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if n > 0 {
		c.transfer.progress(n, true)
	}
	return n, err
}
