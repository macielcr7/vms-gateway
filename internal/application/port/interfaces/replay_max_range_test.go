package interfaces

import "testing"

func TestReplayMaxRangeProvider_InterfaceCompiles(t *testing.T) {
	var _ ReplayMaxRangeProvider = (ReplayMaxRangeProvider)(nil)
}
