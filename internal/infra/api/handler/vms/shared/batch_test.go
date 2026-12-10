package shared

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	"github.com/macielcr7/vms-gateway/internal/config"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func TestToOpenAPIBatchResponse_MapsIDsAndResults(t *testing.T) {
	results := map[uint64]vmsops.CameraOperationResult{
		1: {Status: "started", StreamID: "s1", SessionID: 9},
		2: {Status: "error", Message: "boom", RecordingID: 3, ReplaySessionID: 4},
	}

	var out openapi.BatchOperationResponse
	mw := middleware.New(config.Config{}, nil, nil, nil, nil, nil, nil, nil)
	h := mw.WrapPublic(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		out = ToOpenAPIBatchResponse(r, results)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "http://example/", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if out.CorrelationId == nil || *out.CorrelationId == "" {
		t.Fatalf("expected correlation_id")
	}
	if out.RequestId == nil || *out.RequestId == "" {
		t.Fatalf("expected request_id")
	}

	if len(out.Results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(out.Results))
	}

	r1, ok := out.Results["1"]
	if !ok || r1.Status != openapi.CameraOperationResultStatusStarted {
		t.Fatalf("unexpected result for camera 1: %+v", r1)
	}
	if r1.StreamId == nil || *r1.StreamId != "s1" {
		t.Fatalf("expected stream_id for camera 1")
	}
	if r1.SessionId == nil || *r1.SessionId != 9 {
		t.Fatalf("expected session_id=9")
	}

	r2, ok := out.Results["2"]
	if !ok || r2.Status != openapi.CameraOperationResultStatusError {
		t.Fatalf("unexpected result for camera 2: %+v", r2)
	}
	if r2.Message == nil || *r2.Message != "boom" {
		t.Fatalf("expected message for camera 2")
	}
	if r2.RecordingId == nil || *r2.RecordingId != 3 {
		t.Fatalf("expected recording_id=3")
	}
	if r2.ReplaySessionId == nil || *r2.ReplaySessionId != 4 {
		t.Fatalf("expected replay_session_id=4")
	}
}
