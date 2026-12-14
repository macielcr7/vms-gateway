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

type storageSpy struct {
	signals []health.StorageSignal
}

func (s *storageSpy) ReportDeviceStorage(_ context.Context, req requestcontext.RequestContext, in health.StorageSignal) (uint32, error) {
	if req.SourceService != "vms-engine" {
		return 0, fmt.Errorf("unexpected source service %q", req.SourceService)
	}
	s.signals = append(s.signals, in)
	return 2, nil
}

func TestEngineStorageJSONValidationAndMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)
	at := time.Now().UTC().Add(-time.Second).UnixMilli()
	base := func(fields string) string {
		return fmt.Sprintf(`{"dvr_id":3,"observed_at_ms":%d,"state":"healthy","disk_count":2,"failed_disks":0,"channels":[{"channel":0,"recording":false,"expected":false}]%s}`, at, fields)
	}
	channels := make([]string, 257)
	for i := range channels {
		channels[i] = fmt.Sprintf(`{"channel":%d,"recording":true,"expected":true}`, i)
	}
	maxChannels := `"channels":[` + strings.Join(channels[:256], ",") + `]`
	tooManyChannels := `"channels":[` + strings.Join(channels, ",") + `]`

	tests := []struct {
		name   string
		secret string
		body   string
		state  string
		status int
	}{
		{name: "missing auth", body: base(""), status: 401},
		{name: "wrong auth", secret: "wrong", body: base(""), status: 401},
		{name: "malformed JSON", secret: "test-secret", body: `{`, status: 400},
		{name: "missing DVR", secret: "test-secret", body: fmt.Sprintf(`{"observed_at_ms":%d,"state":"healthy","disk_count":1,"failed_disks":0,"channels":[]}`, at), status: 400},
		{name: "missing channels", secret: "test-secret", body: fmt.Sprintf(`{"dvr_id":3,"observed_at_ms":%d,"state":"healthy","disk_count":1,"failed_disks":0}`, at), status: 400},
		{name: "missing channel flags", secret: "test-secret", body: fmt.Sprintf(`{"dvr_id":3,"observed_at_ms":%d,"state":"healthy","disk_count":1,"failed_disks":0,"channels":[{"channel":0,"recording":false}]}`, at), status: 400},
		{name: "missing recording flag", secret: "test-secret", body: fmt.Sprintf(`{"dvr_id":3,"observed_at_ms":%d,"state":"healthy","disk_count":1,"failed_disks":0,"channels":[{"channel":0,"expected":true}]}`, at), status: 400},
		{name: "zero DVR", secret: "test-secret", body: strings.Replace(base(""), `"dvr_id":3`, `"dvr_id":0`, 1), status: 400},
		{name: "expired observation", secret: "test-secret", body: fmt.Sprintf(`{"dvr_id":3,"observed_at_ms":%d,"state":"healthy","disk_count":1,"failed_disks":0,"channels":[]}`, at-91000), status: 400},
		{name: "future observation", secret: "test-secret", body: fmt.Sprintf(`{"dvr_id":3,"observed_at_ms":%d,"state":"healthy","disk_count":1,"failed_disks":0,"channels":[]}`, at+60000), status: 400},
		{name: "unknown state", secret: "test-secret", body: strings.Replace(base(""), `"healthy"`, `"broken"`, 1), status: 400},
		{name: "disk limit", secret: "test-secret", body: strings.Replace(base(""), `"disk_count":2`, `"disk_count":257`, 1), status: 400},
		{name: "failed disk count exceeds disks", secret: "test-secret", body: strings.Replace(base(""), `"failed_disks":0`, `"failed_disks":3`, 1), status: 400},
		{name: "healthy with failed disk", secret: "test-secret", body: strings.Replace(base(""), `"failed_disks":0`, `"failed_disks":1`, 1), status: 400},
		{name: "degraded without failed disks", secret: "test-secret", body: strings.Replace(base(""), `"state":"healthy","disk_count":2`, `"state":"degraded","disk_count":2`, 1), status: 400},
		{name: "unavailable without failed disk", secret: "test-secret", body: strings.Replace(base(""), `"state":"healthy","disk_count":2`, `"state":"unavailable","disk_count":2`, 1), status: 400},
		{name: "unavailable with confirmed failed disk", secret: "test-secret", body: strings.Replace(base(""), `"state":"healthy","disk_count":2,"failed_disks":0`, `"state":"unavailable","disk_count":2,"failed_disks":1`, 1), state: "unavailable", status: 200},
		{name: "degraded with one disk at risk", secret: "test-secret", body: strings.Replace(base(""), `"state":"healthy","disk_count":2,"failed_disks":0`, `"state":"degraded","disk_count":2,"failed_disks":1`, 1), state: "degraded", status: 200},
		{name: "missing with a disk", secret: "test-secret", body: strings.Replace(base(""), `"state":"healthy","disk_count":2`, `"state":"missing","disk_count":2`, 1), status: 400},
		{name: "duplicate channels", secret: "test-secret", body: strings.Replace(base(""), `{"channel":0,"recording":false,"expected":false}`, `{"channel":0,"recording":false,"expected":false},{"channel":0,"recording":true,"expected":true}`, 1), status: 400},
		{name: "channel out of range", secret: "test-secret", body: strings.Replace(base(""), `"channel":0`, `"channel":65536`, 1), status: 400},
		{name: "maximum channel count", secret: "test-secret", body: fmt.Sprintf(`{"dvr_id":3,"observed_at_ms":%d,"state":"healthy","disk_count":2,"failed_disks":0,%s}`, at, maxChannels), state: "healthy", status: 200},
		{name: "too many channels", secret: "test-secret", body: fmt.Sprintf(`{"dvr_id":3,"observed_at_ms":%d,"state":"healthy","disk_count":2,"failed_disks":0,%s}`, at, tooManyChannels), status: 400},
		{name: "maximum disk counters", secret: "test-secret", body: strings.Replace(base(""), `"state":"healthy","disk_count":2,"failed_disks":0`, `"state":"degraded","disk_count":256,"failed_disks":256`, 1), state: "degraded", status: 200},
		{name: "maximum channel id", secret: "test-secret", body: strings.Replace(base(""), `"channel":0`, `"channel":65535`, 1), state: "healthy", status: 200},
		{name: "valid unknown state", secret: "test-secret", body: strings.Replace(base(""), `"healthy"`, `"unknown"`, 1), state: "unknown", status: 200},
		{name: "valid channel zero with false flags", secret: "test-secret", body: base(""), state: "healthy", status: 200},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			spy := &storageSpy{}
			h := New(shared.NewContext(config.Config{EngineCallbackSecret: "test-secret"}, shared.Dependencies{
				SystemUC: systemuc.Usecase{Storage: spy},
			}))
			rr := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rr)
			c.Request = httptest.NewRequest("POST", "/internal/v1/engine/storage", strings.NewReader(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")
			if tc.secret != "" {
				c.Request.Header.Set("X-Engine-Callback-Secret", tc.secret)
			}
			h.PostInternalV1EngineStorage(c)
			if rr.Code != tc.status {
				t.Fatalf("HTTP %d, want %d: %s", rr.Code, tc.status, rr.Body.String())
			}
			if tc.status == 200 {
				if !strings.Contains(rr.Body.String(), `"resolved_count":2`) {
					t.Fatalf("unexpected response body: %s", rr.Body.String())
				}
				if len(spy.signals) != 1 {
					t.Fatalf("reports=%d, want 1", len(spy.signals))
				}
				got := spy.signals[0]
				if got.DvrID != 3 || got.Storage.State != tc.state || got.Storage.ObservedAt.UnixMilli() != at {
					t.Fatalf("unexpected storage signal: %+v", got)
				}
				if tc.name == "valid channel zero with false flags" && (len(got.Channels) != 1 || got.Channels[0].Channel != 0 || got.Channels[0].Recording || got.Channels[0].Expected) {
					t.Fatalf("channel zero and explicit false flags were not preserved: %+v", got.Channels)
				}
			} else if len(spy.signals) != 0 {
				t.Fatalf("invalid request was reported: %+v", spy.signals)
			}
		})
	}
}
