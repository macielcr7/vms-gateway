package grpcdb

import "testing"

func TestDialResult_ZeroValue(t *testing.T) {
	var r DialResult
	if r.Conn != nil {
		t.Fatalf("expected nil")
	}
}
