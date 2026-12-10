package requestcontext

import "testing"

func TestRequestContext_Normalize(t *testing.T) {
	in := RequestContext{CorrelationID: "  c  ", RequestID: " r ", IdempotencyKey: " k ", SourceService: " s ", IP: " 1.2.3.4 ", UserAgent: " ua "}
	out := in.Normalize()
	if out.CorrelationID != "c" {
		t.Fatalf("expected correlation_id trimmed, got %q", out.CorrelationID)
	}
	if out.RequestID != "r" {
		t.Fatalf("expected request_id trimmed, got %q", out.RequestID)
	}
	if out.IdempotencyKey != "k" {
		t.Fatalf("expected idempotency_key trimmed, got %q", out.IdempotencyKey)
	}
	if out.SourceService != "s" {
		t.Fatalf("expected source_service trimmed, got %q", out.SourceService)
	}
	if out.IP != "1.2.3.4" {
		t.Fatalf("expected ip trimmed, got %q", out.IP)
	}
	if out.UserAgent != "ua" {
		t.Fatalf("expected user_agent trimmed, got %q", out.UserAgent)
	}
}
