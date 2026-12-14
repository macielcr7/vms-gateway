package grpcdb

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	idempotencykeyrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/idempotency/key"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	idempotencypb "github.com/macielcr7/vms-proto-go/gen/database/idempotency"
	"google.golang.org/protobuf/types/known/structpb"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func toAcquireStatus(s idempotencypb.AcquireStatus) idempotencykeyrepo.AcquireStatus {
	switch s {
	case idempotencypb.AcquireStatus_ACQUIRE_STATUS_ACQUIRED:
		return idempotencykeyrepo.AcquireStatusAcquired
	case idempotencypb.AcquireStatus_ACQUIRE_STATUS_ALREADY_IN_PROGRESS:
		return idempotencykeyrepo.AcquireStatusAlreadyInProgress
	case idempotencypb.AcquireStatus_ACQUIRE_STATUS_ALREADY_COMPLETED:
		return idempotencykeyrepo.AcquireStatusAlreadyCompleted
	case idempotencypb.AcquireStatus_ACQUIRE_STATUS_OUTCOME_UNKNOWN:
		return idempotencykeyrepo.AcquireStatusOutcomeUnknown
	case idempotencypb.AcquireStatus_ACQUIRE_STATUS_HASH_MISMATCH:
		return idempotencykeyrepo.AcquireStatusHashMismatch
	default:
		return idempotencykeyrepo.AcquireStatusUnspecified
	}
}

func (r *Repository) AcquireIdempotencyKey(ctx context.Context, rctx requestcontext.RequestContext, scope, key, requestHash string, ttlSeconds uint32) (idempotencykeyrepo.AcquireStatus, map[string]any, error) {
	resp, err := r.client.Idempotency.AcquireIdempotencyKey(ctx, &idempotencypb.AcquireIdempotencyKeyRequest{
		Context:        grpcdbshared.ToCommonRequestContext(rctx),
		Scope:          scope,
		IdempotencyKey: key,
		RequestHash:    requestHash,
		TtlSeconds:     ttlSeconds,
	})
	if err != nil {
		return idempotencykeyrepo.AcquireStatusUnspecified, nil, grpcdbshared.MapGRPCError(err)
	}
	var cached map[string]any
	if resp != nil && resp.CachedResponse != nil {
		cached = resp.CachedResponse.AsMap()
	}
	return toAcquireStatus(resp.GetStatus()), cached, nil
}

func (r *Repository) BeginIdempotencyExecution(ctx context.Context, rctx requestcontext.RequestContext, scope, key string) error {
	_, err := r.client.Idempotency.BeginIdempotencyExecution(ctx, &idempotencypb.BeginIdempotencyExecutionRequest{
		Context:        grpcdbshared.ToCommonRequestContext(rctx),
		Scope:          scope,
		IdempotencyKey: key,
	})
	return grpcdbshared.MapGRPCError(err)
}

func (r *Repository) CompleteIdempotencyKey(ctx context.Context, rctx requestcontext.RequestContext, scope, key string, response map[string]any, outcomeUnknown bool) error {
	st, err := structpb.NewStruct(response)
	if err != nil {
		return err
	}
	_, err = r.client.Idempotency.CompleteIdempotencyKey(ctx, &idempotencypb.CompleteIdempotencyKeyRequest{
		Context:        grpcdbshared.ToCommonRequestContext(rctx),
		Scope:          scope,
		IdempotencyKey: key,
		ResponseJson:   st,
		OutcomeUnknown: outcomeUnknown,
	})
	return grpcdbshared.MapGRPCError(err)
}
