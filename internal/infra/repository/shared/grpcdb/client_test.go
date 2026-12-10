package grpcdb

import "testing"

func TestClient_ZeroValue(t *testing.T) {
	var c Client
	if c.Core != nil || c.Catalog != nil || c.IAM != nil || c.Idempotency != nil || c.Media != nil || c.Auth != nil || c.System != nil {
		t.Fatalf("expected nil clients")
	}
}
