package interfaces

import (
	"context"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

type ReplayMaxRangeProvider interface {
	MaxReplayRange(ctx context.Context, rctx requestcontext.RequestContext) time.Duration
}
