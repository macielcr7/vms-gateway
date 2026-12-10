package middleware

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/config"
)

func TestMediaTransfersReservesIndependentCapacity(t *testing.T) {
	transfers := NewMediaTransfers(config.Config{MediaPlaybackMaxConcurrent: 1, MediaWebSocketMaxConcurrent: 1}, nil)
	started := make(chan struct{})
	finished := make(chan struct{})
	syncReq := httptest.NewRequest(http.MethodGet, "/", nil)
	go func() {
		defer close(finished)
		transfers.Serve(MediaPlayback, httptest.NewRecorder(), syncReq, func(_ http.ResponseWriter, request *http.Request) {
			close(started)
			<-request.Context().Done()
		})
	}()
	<-started
	defer transfers.CloseActive()

	check := func(kind MediaKind, status int) {
		t.Helper()
		rec := httptest.NewRecorder()
		transfers.Serve(kind, rec, httptest.NewRequest(http.MethodGet, "/", nil), func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
		if rec.Code != status {
			t.Fatalf("kind %s returned %d, want %d", kind, rec.Code, status)
		}
	}
	check(MediaPlayback, http.StatusServiceUnavailable)
	check(MediaWebSocket, http.StatusNoContent)
	transfers.BeginDrain()
	check(MediaWebSocket, http.StatusServiceUnavailable)
	transfers.CloseActive()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := transfers.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finished:
	case <-ctx.Done():
		t.Fatal("playback did not honor drain cancellation")
	}
}

func TestMediaTransfersClosesHijackedConnectionOnDrain(t *testing.T) {
	transfers := NewMediaTransfers(config.Config{}, nil)
	server := httptest.NewServer(transfers.Wrap(MediaWebSocket, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = fmt.Fprint(rw, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
		_ = rw.Flush()
		var b [1]byte
		_, _ = conn.Read(b[:])
	})))
	defer server.Close()
	conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprint(conn, "GET / HTTP/1.1\r\nHost: test\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	res, err := http.ReadResponse(reader, nil)
	if err != nil || res.StatusCode != 101 {
		t.Fatalf("upgrade response=%v err=%v", res, err)
	}
	transfers.CloseActive()
	if _, err := reader.ReadByte(); err == nil {
		t.Fatal("hijacked connection stayed open after drain")
	} else if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
		t.Fatal("drain left the socket waiting for its deadline")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := transfers.Wait(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestRecoveryPropagatesInterruptedStreaming(t *testing.T) {
	h := (Middlewares{}).recover()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, "partial")
		panic(http.ErrAbortHandler)
	}))
	w := httptest.NewRecorder()
	defer func() {
		if rec := recover(); rec != http.ErrAbortHandler || strings.TrimSpace(w.Body.String()) != "partial" {
			t.Fatalf("recovery added a new response: panic=%v body=%q", rec, w.Body)
		}
	}()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
}
