package replaysession

import "testing"

func TestReplaySession_Zero(t *testing.T) {
	var s ReplaySession
	if s.ID != 0 {
		t.Fatalf("expected zero")
	}
}
