package go2rtcmetrics

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/service/system/videoperformance"
)

func TestNewAcceptsOnlyDirectOrigins(t *testing.T) {
	for _, raw := range []string{"http://go2rtc:1984", "https://[::1]/", "http://localhost:1984/"} {
		client, err := New(raw)
		if err != nil {
			t.Fatal(err)
		}
		tr := client.httpClient.Transport.(*http.Transport)
		if tr.Proxy != nil || !tr.DisableCompression || client.httpClient.Timeout != 2*time.Second {
			t.Fatal("unexpected transport limits")
		}
	}
	for _, raw := range []string{
		"", "go2rtc:1984", "http:///api", "file://host", "http://user:secret@host",
		"http://host?", "http://host/?token=secret", "http://host/#secret", "http://host:",
		"http://host:0", "http://host:65536", "http://host:80:90", "http://[host]",
		"http://host/stream.html", "http://host/%2F", "http://host/api/streams",
	} {
		if _, err := New(raw); err != errInvalidBaseURL {
			t.Errorf("invalid origin returned %v", err)
		}
	}
}

func TestReadPlaybackConnections(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.RequestURI != "/api/streams" || req.Header.Get("Accept") != "application/json" {
			t.Error("unexpected request")
		}
		_, _ = io.WriteString(w, `{
			"camera-2-17":{"producers":[{"url":"rtsp://private:secret@source"}],"consumers":[
				{"format_name":"webrtc","protocol":"ws+udp","remote_addr":"private"},
				{"format_name":"webrtc","protocol":"ws+tcp"},
				{"format_name":"webrtc","protocol":"ws"},
				{"format_name":"rtsp","protocol":"tcp"},
				{"format_name":"mp4","protocol":"pipe"},
				{"format_name":"mjpeg","protocol":"http","user_agent":"Lavf/1.0"},
				{"format_name":"mjpeg","protocol":"http","user_agent":"FFmpeg/1.0"}
			]},
			"camera-5-80":{"producers":[{"id":2}],"consumers":[
				{"format_name":"mse/fmp4","protocol":"ws"},
				{"format_name":"mp4","protocol":"http"},
				{"format_name":"mjpeg","protocol":"http"},
				{"format_name":"mjpeg","protocol":"ws"}
			]},
			"camera-5-91":{"producers":[{"url":"rtsp://private"}],"consumers":null},
			"camera-5-92":{"consumers":[]},
			"other":{"consumers":[{"format_name":"webrtc","protocol":"ws+udp"}]}
		}`)
	}))
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	reading, err := client.Read(t.Context())
	if err != nil || reading.Connections != 6 || reading.Partial {
		t.Fatalf("count=%d partial=%t err=%v", reading.Connections, reading.Partial, err)
	}
	now := time.Now()
	snapshot := reading.Snapshot(now, videoperformance.Playback{})
	if got := snapshot.Camera(2, 17); !got.Available || got.Connections != 2 || got.Partial {
		t.Fatal(got)
	}
	if got := snapshot.Camera(5, 80); !got.Available || got.Connections != 4 || got.Partial {
		t.Fatal(got)
	}
	if got := snapshot.Camera(5, 91); !got.Available || got.Connections != 0 || got.WithoutViewersSince != now {
		t.Fatal(got)
	}
	if snapshot.Camera(5, 92).Available || snapshot.Camera(5, 17).Available {
		t.Fatal("missing producer or mismatched DVR counted as idle")
	}
}

func TestUnknownConsumerIsPartial(t *testing.T) {
	for _, tc := range []struct {
		body    string
		want    uint64
		partial bool
	}{
		{`{}`, 0, false},
		{`{"camera-1-2":{"producers":[],"consumers":null}}`, 0, false},
		{`{"camera-1-2":{}}`, 0, true},
		{`{"camera-1-2":{"consumers":[{},{"format_name":"future"}]}}`, 0, true},
		{`{"camera-1-2":{"consumers":[{"format_name":"mjpeg","protocol":"unknown"},{"format_name":"webrtc","protocol":"http+udp"}]}}`, 1, true},
	} {
		got, err := countConnections(json.NewDecoder(strings.NewReader(tc.body)))
		if err != nil || got.Connections != tc.want || got.Partial != tc.partial {
			t.Errorf("count=%d partial=%v err=%v", got.Connections, got.Partial, err)
		}
	}
	for _, name := range []string{"camera-0-2", "camera-1-0", "camera-1-02", "camera-02-1", "camera-1-2-alt", "camera-a-1", "camera-1-", "camera-1-18446744073709551616", "archive-3-4"} {
		if _, _, ok := cameraStream(name); ok {
			t.Errorf("unexpected VMS stream %q", name)
		}
	}
}

func TestCameraZeroRequiresSourceAndCompleteConsumers(t *testing.T) {
	for _, stream := range []string{
		`{"consumers":[]}`,
		`{"producers":null,"consumers":[]}`,
		`{"producers":[],"consumers":[]}`,
		`{"producers":[{}],"consumers":[]}`,
		`{"producers":[{"id":1}]}`,
		`{"producers":[{"id":1}],"consumers":[{"format_name":"future"}]}`,
	} {
		reading, err := countConnections(json.NewDecoder(strings.NewReader(`{"camera-1-2":` + stream + `}`)))
		if err != nil {
			t.Fatal(err)
		}
		snapshot := reading.Snapshot(time.Now(), videoperformance.Playback{})
		if got := snapshot.Camera(1, 2); got.Available || !got.WithoutViewersSince.IsZero() {
			t.Fatalf("reported idle for %s", stream)
		}
	}
}

func TestReadBoundariesAndFailures(t *testing.T) {
	var redirected atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/private" {
			redirected.Store(true)
			return
		}
		http.Redirect(w, req, "/private?token=secret", http.StatusFound)
	}))
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Read(t.Context()); err != errUnavailable || redirected.Load() {
		t.Fatal("followed redirect or leaked URL")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := client.Read(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	oversized := `{}` + strings.Repeat(" ", maxResponseBytes-1)
	for _, body := range []string{
		`null`, `[]`, `{"private":`, `{}{}`, `{"camera-2-17":{"consumers":{}}}`,
		`{"camera-2-17":{"consumers":[]},"camera-2-17":{"consumers":[]}}`,
		`{"camera-2-17":{"consumers":[` + strings.Repeat("{},", maxConsumers) + `{}]}}`,
		`{"camera-2-17":{"consumers":[` + strings.Repeat("{},", maxConsumers-1) + `{}]},"camera-2-18":{"consumers":[{}]}}`,
		`{` + strings.Repeat(`"test":{},`, maxStreams) + `"other":{}}`,
		oversized,
	} {
		t.Run("malformed or excessive", func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.(http.Flusher).Flush()
				_, _ = io.WriteString(w, body)
			}))
			defer srv.Close()
			c, err := New(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := c.Read(t.Context()); err != errInvalidResponse || got.Connections != 0 || got.Partial {
				t.Errorf("unexpected count=%d partial=%v err=%v", got.Connections, got.Partial, err)
			}
		})
	}
}
