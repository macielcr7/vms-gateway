package vmsops

import (
	"context"
	"testing"
	"time"
)

func TestTimeoutHelpers(t *testing.T) {
	ctx := withTimeout(context.Background(), 1*time.Millisecond)
	cancelTimeout(ctx)
}
