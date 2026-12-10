package router

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/macielcr7/vms-gateway/internal/config"
	apishared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/requestbody"
)

type benchmarkRecordingItem struct {
	CameraID      int64  `json:"camera_id"`
	Seconds       int64  `json:"seconds"`
	RecordingType string `json:"recording_type,omitempty"`
}
type benchmarkRecordingsRequest struct {
	Recordings []benchmarkRecordingItem `json:"recordings"`
}

func benchmarkRecordingPayload(b testing.TB, count, paddedBytes int) string {
	b.Helper()
	var payload strings.Builder
	payload.WriteString(`{"recordings":[`)
	for i := 1; i <= count; i++ {
		if i > 1 {
			payload.WriteByte(',')
		}
		fmt.Fprintf(&payload, `{"camera_id":%d,"seconds":60,"recording_type":"manual"}`, i)
	}
	payload.WriteString(`]}`)
	if paddedBytes > 0 && payload.Len() > paddedBytes {
		b.Fatalf("payload = %d bytes", payload.Len())
	}
	if paddedBytes > 0 {
		payload.WriteString(strings.Repeat(" ", paddedBytes-payload.Len()))
	}
	return payload.String()
}

// BenchmarkJSONPipeline64Cameras exercises the schema and DTO paths without external services.
func BenchmarkJSONPipeline64Cameras(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	body := benchmarkRecordingPayload(b, 64, 3591)
	validator, err := newOpenAPIRequestValidator()
	if err != nil {
		b.Fatal(err)
	}
	legacy := legacyValidation(b)
	for _, tc := range []struct {
		name                                string
		limited, schema, legacy, idempotent bool
	}{
		{"decode", false, false, false, false},
		{"openapi_decode", false, true, false, false},
		{"limited_openapi_decode_legacy", true, true, true, false},
		{"limited_openapi_decode", true, true, false, false},
		{"limited_idempotent_legacy", true, true, true, true},
		{"limited_idempotent", true, true, false, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			engine := gin.New()
			if tc.limited {
				engine.Use(limitControlBodies(config.Config{}))
			}
			if tc.schema {
				if tc.legacy {
					engine.Use(legacy)
				} else {
					engine.Use(validator)
				}
			}
			engine.POST("/v1/vms/dvr/:dvr_id/recordings/start", func(c *gin.Context) {
				if tc.idempotent {
					var hash string
					if tc.legacy {
						data, err := io.ReadAll(c.Request.Body)
						if err != nil {
							c.Status(http.StatusBadRequest)
							return
						}
						c.Request.Body = io.NopCloser(bytes.NewReader(data))
						hash = requestbody.CanonicalHash(data)
					} else {
						body, ok := c.Request.Body.(*requestbody.Buffer)
						if !ok {
							c.Status(http.StatusBadRequest)
							return
						}
						hash, ok = body.Hash()
						if !ok {
							c.Status(http.StatusBadRequest)
							return
						}
					}
					if len(hash) != 64 {
						c.Status(http.StatusBadRequest)
						return
					}
				}
				var req benchmarkRecordingsRequest
				if err := apishared.DecodeJSON(c.Request.Body, &req); err != nil || len(req.Recordings) != 64 || req.Recordings[63].CameraID != 64 {
					c.Status(http.StatusBadRequest)
					return
				}
				c.Status(http.StatusNoContent)
			})
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				req := httptest.NewRequest(http.MethodPost, "/v1/vms/dvr/1/recordings/start", strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				engine.ServeHTTP(rec, req)
				if rec.Code != http.StatusNoContent {
					b.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
				}
			}
		})
	}
}

// BenchmarkJSONPipelineMixedLatency reports local p50/p95/p99 over an equal mix
// of login, a single camera and two 64-camera operations; no services are called.
func BenchmarkJSONPipelineMixedLatency(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	validator, err := newOpenAPIRequestValidator()
	if err != nil {
		b.Fatal(err)
	}
	legacy := legacyValidation(b)
	type sample struct{ path, body string }
	samples := []sample{
		{"/v1/auth/login", `{"username":"example","password":"sample"}`},
		{"/v1/vms/dvr/1/recordings/start", benchmarkRecordingPayload(b, 1, 0)},
		{"/v1/vms/dvr/1/recordings/start", benchmarkRecordingPayload(b, 64, 3591)},
		{"/v1/vms/dvr/1/recordings/start", benchmarkRecordingPayload(b, 64, 3591)},
	}
	for _, tc := range []struct {
		name      string
		validator gin.HandlerFunc
	}{{"legacy", legacy}, {"optimized", validator}} {
		b.Run(tc.name, func(b *testing.B) {
			engine := gin.New()
			engine.Use(limitControlBodies(config.Config{}), tc.validator)
			engine.POST("/v1/auth/login", func(c *gin.Context) {
				var dto struct {
					Username string `json:"username"`
					Password string `json:"password"`
				}
				if apishared.DecodeJSON(c.Request.Body, &dto) != nil {
					c.Status(http.StatusBadRequest)
					return
				}
				c.Status(http.StatusNoContent)
			})
			engine.POST("/v1/vms/dvr/:dvr_id/recordings/start", func(c *gin.Context) {
				var dto benchmarkRecordingsRequest
				if apishared.DecodeJSON(c.Request.Body, &dto) != nil {
					c.Status(http.StatusBadRequest)
					return
				}
				c.Status(http.StatusNoContent)
			})
			elapsed := make([]int64, b.N)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				s := samples[i%len(samples)]
				started := time.Now()
				req := httptest.NewRequest(http.MethodPost, s.path, strings.NewReader(s.body))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				engine.ServeHTTP(rec, req)
				elapsed[i] = time.Since(started).Nanoseconds()
				if rec.Code != http.StatusNoContent {
					b.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
				}
			}
			b.StopTimer()
			sort.Slice(elapsed, func(i, j int) bool { return elapsed[i] < elapsed[j] })
			for _, p := range []int{50, 95, 99} {
				b.ReportMetric(float64(elapsed[(len(elapsed)-1)*p/100]), fmt.Sprintf("p%d-ns", p))
			}
		})
	}
}
