package session

import "testing"

func TestSession_Zero(t *testing.T) {
	var s Session
	if s.SessionID != 0 {
		t.Fatalf("expected zero")
	}
}
