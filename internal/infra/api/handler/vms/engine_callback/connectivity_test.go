package enginecallback

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	systemuc "github.com/macielcr7/vms-gateway/internal/application/usecase/system"
	"github.com/macielcr7/vms-gateway/internal/config"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	health "github.com/macielcr7/vms-gateway/internal/domain/repository/system/device_health_event"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
)

type signalSpy struct{ signals []health.Signal }

func (s *signalSpy) ReportDeviceConnectivity(_ context.Context, req requestcontext.RequestContext, in health.Signal) (uint32, error) {
	if req.SourceService != "vms-engine" {
		return 0, fmt.Errorf("unexpected source")
	}
	s.signals = append(s.signals, in)
	return 1, nil
}

func TestEngineConnectivity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	spy := &signalSpy{}
	h := New(shared.NewContext(config.Config{EngineCallbackSecret: "test-secret"}, shared.Dependencies{SystemUC: systemuc.Usecase{Connectivity: spy}}))
	at := time.Now().UTC().Add(-time.Second).UnixMilli()
	for _, tc := range []struct {
		name, secret, fields string
		at                   int64
		want                 int
	}{
		{"missing auth", "", "", at, 401},
		{"missing channel", "test-secret", `,"camera_id":7`, at, 400},
		{"missing camera", "test-secret", `,"channel":0`, at, 400},
		{"invalid channel", "test-secret", `,"camera_id":7,"channel":-1`, at, 400},
		{"expired", "test-secret", "", at - 91000, 400},
		{"future", "test-secret", "", at + 60000, 400},
		{"login", "test-secret", "", at, 200},
		{"video", "test-secret", `,"camera_id":7,"channel":0`, at, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rr)
			c.Request = httptest.NewRequest("POST", "/internal/v1/engine/connectivity", strings.NewReader(fmt.Sprintf(`{"dvr_id":3,"observed_at_ms":%d%s}`, tc.at, tc.fields)))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Request.Header.Set("X-Engine-Callback-Secret", tc.secret)
			h.PostInternalV1EngineConnectivity(c)
			if rr.Code != tc.want {
				t.Fatalf("HTTP %d, want %d", rr.Code, tc.want)
			}
		})
	}
	if len(spy.signals) != 2 || spy.signals[0].CameraID != nil || spy.signals[1].Channel == nil || *spy.signals[1].Channel != 0 || *spy.signals[1].CameraID != 7 {
		t.Fatalf("unexpected observations: %+v", spy.signals)
	}
}

func TestEngineVideoQuality(t *testing.T) {
	gin.SetMode(gin.TestMode)
	spy := &signalSpy{}
	h := New(shared.NewContext(config.Config{EngineCallbackSecret: "test-secret"}, shared.Dependencies{SystemUC: systemuc.Usecase{Connectivity: spy}}))
	at := time.Now().UTC().Add(-time.Second).UnixMilli()
	const ok = `,"quality":{"state":"ok","mode":"tcp","profile":"main","fps":24.9,"bitrate_kbps":482,"window_ms":10001,"dropped_packets":1}`
	const camera = `,"camera_id":17,"channel":0`
	for _, tc := range []struct {
		name, fields string
		code         int
	}{
		{"no auth", camera + ok, 401}, {"old endpoint", camera + ok, 400}, {"no channel", ok, 400},
		{"missing quality", camera, 400}, {"unknown mode", camera + strings.Replace(ok, "tcp", "none", 1), 400},
		{"no frames", camera + strings.Replace(ok, "24.9", "0", 1), 400},
		{"invalid state", camera + strings.Replace(ok, "ok", "lost", 1), 400},
		{"missing counter", camera + strings.Replace(ok, `,"dropped_packets":1`, "", 1), 400},
		{"oversized window", camera + strings.Replace(ok, "10001", "90001", 1), 400},
		{"recent video", camera + ok, 200},
		{"stalled", camera + strings.Replace(ok, "ok", "frozen", 1), 200},
		{"never started", camera + strings.NewReplacer("ok", "no_video", "24.9", "0").Replace(ok), 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rr)
			c.Request = httptest.NewRequest("POST", "/internal/v1/engine/video-quality", strings.NewReader(fmt.Sprintf(`{"dvr_id":2,"observed_at_ms":%d%s}`, at, tc.fields)))
			c.Request.Header.Set("Content-Type", "application/json")
			if tc.code != 401 {
				c.Request.Header.Set("X-Engine-Callback-Secret", "test-secret")
			}
			if tc.name == "old endpoint" {
				h.PostInternalV1EngineConnectivity(c)
			} else {
				h.PostInternalV1EngineVideoQuality(c)
			}
			if rr.Code != tc.code {
				t.Fatalf("HTTP %d, want %d", rr.Code, tc.code)
			}
		})
	}
	if len(spy.signals) != 3 {
		t.Fatalf("got %d signals", len(spy.signals))
	}
	for i, state := range []string{"ok", "frozen", "no_video"} {
		q := spy.signals[i].Quality
		if q == nil || q.State != state || q.DroppedPackets != 1 || q.WindowMS != 10001 || q.ObservedAt.UnixMilli() != at {
			t.Fatalf("quality %+v", q)
		}
	}
}
