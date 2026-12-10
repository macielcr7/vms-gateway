package metrics

import (
	"strings"
	"testing"
	"time"
)

func TestCollector_ObserveAndRender(t *testing.T) {
	c := NewCollector()
	c.Observe(`route"1`, "GET", 200, 1500*time.Millisecond)
	c.Observe(`route"1`, "GET", 200, 500*time.Millisecond)
	c.ObserveEngineRoute("start_live", "accepted")
	c.ObserveEngineRouteRetry("start_live")
	c.ObserveLiveStreamSwitch("manual", "main", "sub", "switched")
	c.SetLiveStreamEffectiveType(10, 1, "sub")
	c.SetEnginesReady(3)

	out := c.PrometheusText()
	if !strings.Contains(out, "vms_gateway_http_requests_total") {
		t.Fatalf("expected requests metric")
	}
	if !strings.Contains(out, `route="route\"1",`) && !strings.Contains(out, `route="route\"1"}`) {
		t.Fatalf("expected escaped route label, got:\n%s", out)
	}
	if !strings.Contains(out, `status="200"`) {
		t.Fatalf("expected status label")
	}
	if !strings.Contains(out, "vms_gateway_http_request_duration_seconds_sum") {
		t.Fatalf("expected duration sum metric")
	}
	if !strings.Contains(out, "vms_gateway_http_request_duration_seconds_count") {
		t.Fatalf("expected duration count metric")
	}
	if !strings.Contains(out, `vms_gateway_engine_route_total{operation="start_live",result="accepted"} 1`) {
		t.Fatalf("expected engine route metric, got:\n%s", out)
	}
	if !strings.Contains(out, `vms_gateway_engine_route_retry_total{operation="start_live"} 1`) {
		t.Fatalf("expected engine route retry metric, got:\n%s", out)
	}
	if !strings.Contains(out, "vms_gateway_engines_ready 3") {
		t.Fatalf("expected engines ready gauge, got:\n%s", out)
	}
	if !strings.Contains(out, `vms_live_stream_switch_total{from="main",reason="manual",status="switched",to="sub"} 1`) {
		t.Fatalf("expected live stream switch metric, got:\n%s", out)
	}
	if !strings.Contains(out, `vms_live_stream_effective_type{camera_id="10",dvr_id="1",type="sub"} 1`) {
		t.Fatalf("expected live stream effective gauge, got:\n%s", out)
	}
}

func TestCollector_Handler(t *testing.T) {
	c := NewCollector()
	c.Observe("healthz", "GET", 200, 5*time.Millisecond)

	out := c.PrometheusText()
	if !strings.Contains(out, "vms_gateway_http_requests_total") {
		t.Fatalf("expected prometheus metric output, got:\n%s", out)
	}
	if !strings.Contains(out, `route="healthz"`) {
		t.Fatalf("expected route label, got:\n%s", out)
	}
}
func TestLiveEffectiveTypeBoundsObservedCameras(t *testing.T) {
	c := NewCollector()
	for i := 1; i <= maxObservedLiveCameras+1; i++ {
		c.SetLiveStreamEffectiveType(uint64(i), 1, "main")
	}
	if count := len(c.liveSeen); count != maxObservedLiveCameras {
		t.Fatalf("live metric tracked %d cameras", count)
	}
	if _, exists := c.liveSeen[liveCameraKey{camera: "1", dvr: "1"}]; exists {
		t.Fatal("oldest camera survived capacity eviction")
	}
	if out := c.PrometheusText(); strings.Contains(out, "camera_id=\"1\",dvr_id=\"1\"") {
		t.Fatal("evicted camera still exports series")
	}
}
