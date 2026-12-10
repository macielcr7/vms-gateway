package vmsops

import "testing"

func TestDefaultLiveStreamID(t *testing.T) {
	t.Parallel()

	if got := defaultLiveStreamID(7, 9); got != "camera-7-9" {
		t.Fatalf("defaultLiveStreamID()=%q", got)
	}
}
