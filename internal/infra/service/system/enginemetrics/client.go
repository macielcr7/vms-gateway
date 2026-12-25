// Package enginemetrics reads the Engine metrics used for video performance.
package enginemetrics

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/service/system/videoperformance"
)

const (
	maxResponseBytes = 128 * 1024
	requestTimeout   = 2 * time.Second
)

var (
	errInvalidBaseURL  = errors.New("invalid Engine metrics base URL")
	errUnavailable     = errors.New("Engine metrics unavailable")
	errInvalidResponse = errors.New("invalid Engine metrics response")
)

// Client reads a fixed Engine metrics endpoint.
type Client struct {
	endpoint   string
	httpClient *http.Client
}

// New creates a direct HTTP client for the root URL of an Engine.
func New(baseURL string) (*Client, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Opaque != "" || parsed.User != nil || !validAuthority(parsed) ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.RawPath != "" ||
		parsed.ForceQuery || parsed.RawQuery != "" || strings.Contains(baseURL, "#") {
		return nil, errInvalidBaseURL
	}
	parsed.Path = "/metrics"

	return &Client{
		endpoint: parsed.String(),
		httpClient: &http.Client{
			Transport: &http.Transport{
				DisableCompression:     true,
				IdleConnTimeout:        30 * time.Second,
				MaxResponseHeaderBytes: 16 * 1024,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
			Timeout: requestTimeout,
		},
	}, nil
}

func validAuthority(parsed *url.URL) bool {
	hostname := parsed.Hostname()
	if hostname == "" || strings.HasSuffix(parsed.Host, ":") {
		return false
	}
	if strings.HasPrefix(parsed.Host, "[") {
		ip, err := netip.ParseAddr(hostname)
		if err != nil || !ip.Is6() || ip.Zone() != "" {
			return false
		}
	} else if strings.ContainsAny(hostname, "[]:%") {
		return false
	}
	if port := parsed.Port(); port != "" {
		value, err := strconv.ParseUint(port, 10, 16)
		return err == nil && value != 0
	}
	return true
}

// Read retrieves the allowed Engine metrics with exact counts and bounded input.
func (c *Client) Read(ctx context.Context) (videoperformance.Sample, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint, nil)
	if err != nil {
		return videoperformance.Sample{}, errUnavailable
	}
	request.Header.Set("Accept", "text/plain")
	response, err := c.httpClient.Do(request)
	if err != nil {
		return videoperformance.Sample{}, requestError(ctx)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return videoperformance.Sample{}, errUnavailable
	}
	if response.ContentLength > maxResponseBytes {
		return videoperformance.Sample{}, errInvalidResponse
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return videoperformance.Sample{}, requestError(ctx)
	}
	if len(body) > maxResponseBytes {
		return videoperformance.Sample{}, errInvalidResponse
	}
	return parseSample(string(body))
}

func requestError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errUnavailable
}

func parseSample(body string) (videoperformance.Sample, error) {
	var sample videoperformance.Sample
	var trimEnabled uint64
	counts := map[string]*uint64{
		"vms_engine_live_streams_active":                          &sample.LiveStreams,
		"vms_engine_video_quality_awaiting_first_sample":          &sample.AwaitingFirstSample,
		"vms_engine_video_quality_failures_total":                 &sample.QualityFailuresTotal,
		"vms_engine_streaming_hub_batched_writes_total":           &sample.BatchedWritesTotal,
		"vms_engine_streaming_hub_queue_drops_total":              &sample.DropsTotal,
		"vms_engine_streaming_hub_queue_drops_send_failure_total": &sample.SendFailuresTotal,
		"vms_engine_streaming_hub_queue_drops_preconfig_total":    &sample.PreconfigDropsTotal,
		"vms_engine_streaming_hub_buffer_bytes":                   &sample.BufferBytes,
		"vms_engine_idle_memory_trim_enabled":                     &trimEnabled,
		"vms_engine_idle_memory_trim_released_total":              &sample.TrimReleasedTotal,
		"vms_engine_idle_memory_trim_unchanged_total":             &sample.TrimUnchangedTotal,
		"vms_engine_idle_memory_trim_unsupported_total":           &sample.TrimUnsupportedTotal,
	}
	gauges := map[string]*float64{
		"vms_engine_uptime_seconds":                         &sample.UptimeSeconds,
		"vms_engine_idle_memory_trim_last_duration_seconds": &sample.TrimLastDurationSeconds,
	}
	seen := make(map[string]struct{}, len(counts)+len(gauges))
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		name := line
		if boundary := strings.IndexAny(line, " \t{"); boundary >= 0 {
			name = line[:boundary]
		}
		count, gauge := counts[name], gauges[name]
		if count == nil && gauge == nil {
			continue
		}
		fields := strings.Fields(line)
		if _, duplicate := seen[name]; duplicate || len(fields) != 2 || fields[0] != name {
			return videoperformance.Sample{}, errInvalidResponse
		}
		seen[name] = struct{}{}

		if count != nil {
			value, err := strconv.ParseUint(fields[1], 10, 64)
			if err != nil {
				return videoperformance.Sample{}, errInvalidResponse
			}
			*count = value
			continue
		}
		value, err := strconv.ParseFloat(fields[1], 64)
		if err != nil || value < 0 || math.IsNaN(value) || math.IsInf(value, 0) ||
			strings.ContainsAny(fields[1], "_xXpP") {
			return videoperformance.Sample{}, errInvalidResponse
		}
		*gauge = value
	}
	if len(seen) != len(counts)+len(gauges) || trimEnabled > 1 {
		return videoperformance.Sample{}, errInvalidResponse
	}
	sample.TrimEnabled = trimEnabled == 1
	return sample, nil
}
