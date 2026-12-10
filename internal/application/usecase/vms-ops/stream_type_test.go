package vmsops

import (
	"testing"

	cameratype "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/camera"
)

func TestToEngineStreamType(t *testing.T) {
	t.Parallel()

	if got := toEngineStreamType(cameratype.StreamTypeSub); got != 2 {
		t.Fatalf("sub=%d", got)
	}
	if got := toEngineStreamType(cameratype.StreamTypeMain); got != 1 {
		t.Fatalf("main=%d", got)
	}
	if got := toEngineStreamType(cameratype.StreamType("other")); got != 1 {
		t.Fatalf("default=%d", got)
	}
}
