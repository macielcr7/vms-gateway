package enginemetrics

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/service/system/videoperformance"
)

const validMetrics = `# HELP vms_engine_uptime_seconds Engine uptime.
vms_engine_uptime_seconds 123.5
vms_engine_live_streams_active 16
vms_engine_video_quality_awaiting_first_sample 2
vms_engine_video_quality_failures_total 5
vms_engine_streaming_hub_batched_writes_total 18446744073709551615
vms_engine_streaming_hub_queue_drops_total 15
vms_engine_streaming_hub_queue_drops_send_failure_total 14
vms_engine_streaming_hub_queue_drops_preconfig_total 1
vms_engine_streaming_hub_buffer_bytes 123456
vms_engine_idle_memory_trim_enabled 1
vms_engine_idle_memory_trim_released_total 6
vms_engine_idle_memory_trim_unchanged_total 7
vms_engine_idle_memory_trim_unsupported_total 8
vms_engine_idle_memory_trim_last_duration_seconds 0.001500
vms_engine_build_info{instance="private-engine.example"} 1
vms_engine_live_streams_active_extra ignored
`

func TestReadMapsAllowedMetrics(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.RequestURI() != "/metrics" {
			t.Errorf("unexpected metrics request %s %s", req.Method, req.URL.RequestURI())
		}
		if req.Header.Get("Accept") != "text/plain" || req.Header.Get("Authorization") != "" {
			t.Error("unexpected request headers")
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		if _, err := io.WriteString(w, validMetrics); err != nil {
			t.Errorf("write fixture: %v", err)
		}
	}))
	defer server.Close()

	sample, err := newTestClient(t, server.URL+"/").Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	expected := videoperformance.Sample{
		UptimeSeconds:           123.5,
		LiveStreams:             16,
		AwaitingFirstSample:     2,
		QualityFailuresTotal:    5,
		BatchedWritesTotal:      math.MaxUint64,
		DropsTotal:              15,
		SendFailuresTotal:       14,
		PreconfigDropsTotal:     1,
		BufferBytes:             123456,
		TrimEnabled:             true,
		TrimReleasedTotal:       6,
		TrimUnchangedTotal:      7,
		TrimUnsupportedTotal:    8,
		TrimLastDurationSeconds: 0.0015,
	}
	if sample != expected {
		t.Errorf("got %+v, want %+v", sample, expected)
	}
}

func TestNewValidatesBaseURL(t *testing.T) {
	for _, baseURL := range []string{
		"http://engine", "http://engine:9090/", "https://engine.example/",
		"http://127.0.0.1:9000", "https://[::1]:9090",
	} {
		t.Run(baseURL, func(t *testing.T) {
			client := newTestClient(t, baseURL)
			if got := client.httpClient.Transport.(*http.Transport).Proxy; got != nil {
				t.Error("unexpected proxy function")
			}
		})
	}

	for _, baseURL := range []string{
		"", "engine:9090", "//engine", "ftp://engine", "http:engine", "http:///metrics",
		"http://engine/metrics", "http://engine//", "http://engine/%2e",
		"http://engine%2f", "http://engine/%2f", "http://engine/?x=secret",
		"http://engine?", "http://engine#secret", "http://engine/#",
		"http://user:secret@engine", "http://@engine", "http://engine:",
		"http://engine:0", "http://engine:65536", "http://engine:bad",
		"http://engine:80:90", "http://[engine]:80", "http://[]:80",
	} {
		t.Run(baseURL, func(t *testing.T) {
			if _, err := New(baseURL); err != errInvalidBaseURL {
				t.Errorf("got %v, want %v", err, errInvalidBaseURL)
			}
		})
	}
}

func TestParseSampleRejectsInvalidMetrics(t *testing.T) {
	for _, test := range []struct {
		name        string
		original    string
		replacement string
	}{
		{"missing", "vms_engine_streaming_hub_buffer_bytes 123456\n", ""},
		{"duplicate", "vms_engine_live_streams_active 16", "vms_engine_live_streams_active 16\nvms_engine_live_streams_active 16"},
		{"labeled", "vms_engine_live_streams_active 16", `vms_engine_live_streams_active{engine="private-engine.example"} 16`},
		{"timestamped", "vms_engine_live_streams_active 16", "vms_engine_live_streams_active 16 123"},
		{"boolean outside range", "vms_engine_idle_memory_trim_enabled 1", "vms_engine_idle_memory_trim_enabled 2"},
		{"fractional count", "vms_engine_live_streams_active 16", "vms_engine_live_streams_active 1.5"},
		{"negative count", "vms_engine_live_streams_active 16", "vms_engine_live_streams_active -1"},
		{"count overflow", "18446744073709551615", "18446744073709551616"},
		{"not a number", "vms_engine_uptime_seconds 123.5", "vms_engine_uptime_seconds NaN"},
		{"infinity", "vms_engine_uptime_seconds 123.5", "vms_engine_uptime_seconds +Inf"},
		{"negative duration", "0.001500", "-0.001500"},
		{"overflowing gauge", "123.5", "1e999"},
		{"hexadecimal gauge", "123.5", "0x1p0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := strings.Replace(validMetrics, test.original, test.replacement, 1)
			if sample, err := parseSample(input); err != errInvalidResponse || sample != (videoperformance.Sample{}) {
				t.Errorf("got %+v and %v, want a zero sample and %v", sample, err, errInvalidResponse)
			}
		})
	}
}

func TestParseSampleAcceptsDisabledTrim(t *testing.T) {
	body := strings.Replace(validMetrics, "vms_engine_idle_memory_trim_enabled 1", "vms_engine_idle_memory_trim_enabled 0", 1)
	sample, err := parseSample(body)
	if err != nil || sample.TrimEnabled {
		t.Fatalf("got enabled=%v and error %v, want disabled and no error", sample.TrimEnabled, err)
	}
}

func TestReadRejectsRedirectAndStatus(t *testing.T) {
	var reachedRedirect atomic.Bool
	destination := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		reachedRedirect.Store(true)
	}))
	defer destination.Close()

	for _, status := range []int{http.StatusFound, http.StatusBadGateway} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Location", destination.URL)
				w.WriteHeader(status)
				if _, err := io.WriteString(w, "private upstream message"); err != nil {
					t.Errorf("write fixture: %v", err)
				}
			}))
			defer source.Close()

			if _, err := newTestClient(t, source.URL).Read(context.Background()); err != errUnavailable {
				t.Errorf("got %v, want %v", err, errUnavailable)
			}
		})
	}
	if reachedRedirect.Load() {
		t.Error("followed an upstream redirect")
	}
}

func TestReadLimitsResponseSize(t *testing.T) {
	for _, test := range []struct {
		name     string
		excess   int
		streamed bool
	}{
		{"at limit", 0, true},
		{"oversized with length header", 1, false},
		{"oversized with streamed body", 1, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := validMetrics + "#" + strings.Repeat("x", maxResponseBytes-len(validMetrics)-1+test.excess)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if test.streamed {
					w.(http.Flusher).Flush()
				} else {
					w.Header().Set("Content-Length", strconv.Itoa(len(body)))
				}
				_, _ = io.WriteString(w, body) // The client can close an oversized response early.
			}))
			defer server.Close()

			_, err := newTestClient(t, server.URL).Read(context.Background())
			if test.excess == 0 && err != nil {
				t.Errorf("expected the exact limit to be accepted, got %v", err)
			}
			if test.excess > 0 && err != errInvalidResponse {
				t.Errorf("got %v, want %v", err, errInvalidResponse)
			}
		})
	}
}

func TestReadCancellationAndTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.(http.Flusher).Flush()
		<-req.Context().Done()
	}))
	defer server.Close()

	client := newTestClient(t, server.URL)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Read(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context cancellation", err)
	}
	client.httpClient.Timeout = 50 * time.Millisecond
	if _, err := client.Read(context.Background()); err != errUnavailable {
		t.Errorf("got %v, want a safe timeout error", err)
	}
}

func newTestClient(t *testing.T, baseURL string) *Client {
	t.Helper()
	client, err := New(baseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.httpClient.CloseIdleConnections)
	return client
}
