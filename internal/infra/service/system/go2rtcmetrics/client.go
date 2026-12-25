// Package go2rtcmetrics reads only the connection count of VMS playback clients.
package go2rtcmetrics

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/service/system/videoperformance"
)

const (
	requestTimeout   = 2 * time.Second
	maxResponseBytes = 2 << 20
	maxStreams       = videoperformance.MaxPlaybackCameras
	maxConsumers     = 8192
)

var (
	errInvalidBaseURL  = errors.New("invalid go2rtc metrics base URL")
	errUnavailable     = errors.New("go2rtc metrics unavailable")
	errInvalidResponse = errors.New("invalid go2rtc metrics response")
)

type Client struct {
	endpoint   string
	httpClient *http.Client
}

// New accepts an internal HTTP origin, never a public player or a signed URL.
func New(rawURL string) (*Client, error) {
	base, err := url.Parse(rawURL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") ||
		base.Opaque != "" || base.User != nil || !validAuthority(base) ||
		(base.Path != "" && base.Path != "/") || base.RawPath != "" ||
		base.ForceQuery || base.RawQuery != "" || strings.Contains(rawURL, "#") {
		return nil, errInvalidBaseURL
	}
	base.Path = "/api/streams"
	return &Client{
		endpoint: base.String(),
		httpClient: &http.Client{
			Timeout: requestTimeout,
			Transport: &http.Transport{
				DisableCompression:     true,
				IdleConnTimeout:        30 * time.Second,
				MaxConnsPerHost:        1,
				MaxResponseHeaderBytes: 16 << 10,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func validAuthority(base *url.URL) bool {
	host := base.Hostname()
	if host == "" || strings.HasSuffix(base.Host, ":") {
		return false
	}
	if strings.HasPrefix(base.Host, "[") {
		ip, err := netip.ParseAddr(host)
		if err != nil || !ip.Is6() || ip.Zone() != "" {
			return false
		}
	} else if strings.ContainsAny(host, "[]:%") {
		return false
	}
	if port := base.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		return err == nil && n > 0
	}
	return true
}

// Read never returns transport errors or JSON contents, which can contain
// addresses, signed source URLs, peer descriptions and other sensitive data.
func (c *Client) Read(ctx context.Context) (videoperformance.PlaybackReading, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint, nil)
	if err != nil {
		return videoperformance.PlaybackReading{}, errUnavailable
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return videoperformance.PlaybackReading{}, ctx.Err()
		}
		return videoperformance.PlaybackReading{}, errUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return videoperformance.PlaybackReading{}, errUnavailable
	}
	if resp.ContentLength > maxResponseBytes {
		return videoperformance.PlaybackReading{}, errInvalidResponse
	}
	reader := &io.LimitedReader{R: resp.Body, N: maxResponseBytes + 1}
	reading, err := countConnections(json.NewDecoder(reader))
	if ctx.Err() != nil {
		return videoperformance.PlaybackReading{}, ctx.Err()
	}
	if err != nil || reader.N == 0 {
		return videoperformance.PlaybackReading{}, errInvalidResponse
	}
	return reading, nil
}

// Parse one stream and one consumer at a time. A size bound alone would still
// permit large allocations for arrays containing thousands of empty objects.
func countConnections(dec *json.Decoder) (videoperformance.PlaybackReading, error) {
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return videoperformance.PlaybackReading{}, errInvalidResponse
	}
	var reading videoperformance.PlaybackReading
	var inspected int
	for i := 0; dec.More(); i++ {
		key, err := dec.Token()
		name, ok := key.(string)
		if err != nil || !ok || i >= maxStreams {
			return videoperformance.PlaybackReading{}, errInvalidResponse
		}
		dvrID, cameraID, valid := cameraStream(name)
		if !valid {
			var discard struct{}
			if dec.Decode(&discard) != nil {
				return videoperformance.PlaybackReading{}, errInvalidResponse
			}
			continue
		}
		var stream struct {
			Producers producerPresence `json:"producers"`
			Consumers json.RawMessage  `json:"consumers"`
		}
		totals := counters{inspected: inspected}
		if dec.Decode(&stream) != nil || !totals.addConsumers(stream.Consumers) {
			return videoperformance.PlaybackReading{}, errInvalidResponse
		}
		inspected = totals.inspected
		if !reading.AddCamera(dvrID, cameraID, videoperformance.CameraReading{
			Connections: totals.connections,
			Partial:     totals.partial,
			HasProducer: bool(stream.Producers),
		}) {
			return videoperformance.PlaybackReading{}, errInvalidResponse
		}
	}
	if token, err := dec.Token(); err != nil || token != json.Delim('}') {
		return videoperformance.PlaybackReading{}, errInvalidResponse
	}
	if _, err := dec.Token(); err != io.EOF {
		return videoperformance.PlaybackReading{}, errInvalidResponse
	}
	return reading, nil
}

// Idle routes may contain only a source URL. Check for a non-empty producer
// object without copying its credentials or retaining the producer list.
type producerPresence bool

func (p *producerPresence) UnmarshalJSON(raw []byte) error {
	*p = false
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		return nil
	}
	tok, err := dec.Token()
	*p = producerPresence(err == nil && tok == json.Delim('{') && dec.More())
	return nil
}

func cameraStream(name string) (uint64, uint64, bool) {
	raw, ok := strings.CutPrefix(name, "camera-")
	if !ok {
		return 0, 0, false
	}
	dvr, camera, ok := strings.Cut(raw, "-")
	if !ok || dvr == "" || camera == "" || dvr[0] == '0' || camera[0] == '0' {
		return 0, 0, false
	}
	dvrID, errDVR := strconv.ParseUint(dvr, 10, 64)
	cameraID, errCamera := strconv.ParseUint(camera, 10, 64)
	return dvrID, cameraID, errDVR == nil && errCamera == nil
}

type counters struct {
	inspected   int
	connections uint64
	partial     bool
}

type consumer struct {
	Format    string `json:"format_name"`
	Protocol  string `json:"protocol"`
	UserAgent string `json:"user_agent"`
}

func (t *counters) addConsumers(raw json.RawMessage) bool {
	if len(raw) == 0 {
		t.partial = true
		return true
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	token, err := dec.Token()
	if err != nil {
		return false
	}
	if token == nil { // go2rtc serializes an idle stream's consumers as null.
		return true
	}
	if token != json.Delim('[') {
		return false
	}
	for dec.More() {
		var item consumer
		if t.inspected >= maxConsumers || dec.Decode(&item) != nil {
			return false
		}
		t.inspected++
		t.add(item)
	}
	token, err = dec.Token()
	return err == nil && token == json.Delim(']')
}

func (t *counters) add(c consumer) {
	format := strings.ToLower(c.Format)
	protocol := strings.ToLower(c.Protocol)
	agent := strings.ToLower(c.UserAgent)
	switch {
	case format == "rtsp" || format == "ffmpeg" || protocol == "rtsp" || protocol == "pipe" ||
		strings.Contains(agent, "ffmpeg") || strings.Contains(agent, "lavf"):
		// Internal restreams and transcoders are not viewers.
	case format == "webrtc" && (protocol == "ws" || protocol == "http"):
		// Signalling only. The selected ICE pair adds the transport suffix.
	case format == "webrtc" && (protocol == "ws+udp" || protocol == "ws+tcp" || protocol == "http+udp" || protocol == "http+tcp"):
		t.connections++
	case (format == "mse/fmp4" || format == "mse" || format == "mp4" || format == "mjpeg" || format == "mpjpeg") &&
		(protocol == "ws" || protocol == "http"):
		t.connections++
	default:
		t.partial = true
	}
}
