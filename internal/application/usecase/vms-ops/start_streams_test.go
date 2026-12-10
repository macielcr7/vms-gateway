package vmsops

import (
	"context"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

func TestStartStreams_Unavailable(t *testing.T) {
	_, err := (Usecase{}).StartStreams(context.Background(), requestcontext.RequestContext{}, 1, []uint64{1})
	if err != interfaces.ErrUnavailable {
		t.Fatalf("expected ErrUnavailable")
	}
}
