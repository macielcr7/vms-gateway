package recording_policy_binding

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bindingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy_binding"
)

type ListFilter struct {
	ScopeKind string
	ScopeIDs  []uint64
}

type UpsertParams struct {
	ScopeKind         string
	ScopeID           uint64
	RecordingPolicyID uint64
	RetentionDays     uint32
}

type Repository interface {
	ListRecordingPolicyBindings(ctx context.Context, rctx requestcontext.RequestContext, filter ListFilter) ([]bindingentity.Binding, error)
	UpsertRecordingPolicyBinding(ctx context.Context, rctx requestcontext.RequestContext, params UpsertParams) (bindingentity.Binding, error)
	DeleteRecordingPolicyBinding(ctx context.Context, rctx requestcontext.RequestContext, scopeKind string, scopeID uint64) (bool, error)
}
