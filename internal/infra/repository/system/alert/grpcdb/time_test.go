package grpcdb

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestTsToTimePtr(t *testing.T) {
	t.Parallel()

	if got := tsPtr(nil); got != nil {
		t.Fatalf("expected nil")
	}

	source := time.Date(2026, 3, 14, 12, 0, 0, 0, time.FixedZone("x", -3*3600))
	got := tsPtr(timestamppb.New(source))
	if got == nil || !got.Equal(source.UTC()) {
		t.Fatalf("got=%v want=%v", got, source.UTC())
	}
}
