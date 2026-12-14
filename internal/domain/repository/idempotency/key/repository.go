package key

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

type AcquireStatus string

const (
	AcquireStatusUnspecified       AcquireStatus = "unspecified"
	AcquireStatusAcquired          AcquireStatus = "acquired"
	AcquireStatusAlreadyInProgress AcquireStatus = "already_in_progress"
	AcquireStatusAlreadyCompleted  AcquireStatus = "already_completed"
	AcquireStatusOutcomeUnknown    AcquireStatus = "outcome_unknown"
	AcquireStatusHashMismatch      AcquireStatus = "hash_mismatch"
)

type Repository interface {
	AcquireIdempotencyKey(ctx context.Context, rctx requestcontext.RequestContext, scope, key, requestHash string, ttlSeconds uint32) (AcquireStatus, map[string]any, error)
	BeginIdempotencyExecution(ctx context.Context, rctx requestcontext.RequestContext, scope, key string) error
	CompleteIdempotencyKey(ctx context.Context, rctx requestcontext.RequestContext, scope, key string, response map[string]any, outcomeUnknown bool) error
}
