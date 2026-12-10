package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bindingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy_binding"
	bindingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_policy_binding"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) ListRecordingPolicyBindings(ctx context.Context, rctx requestcontext.RequestContext, filter bindingrepo.ListFilter) ([]bindingentity.Binding, error) {
	resp, err := r.client.Media.ListRecordingPolicyBindings(ctx, &mediapb.ListRecordingPolicyBindingsRequest{
		Context:   grpcdbshared.ToCommonRequestContext(rctx),
		ScopeKind: filter.ScopeKind,
		ScopeIds:  append([]uint64(nil), filter.ScopeIDs...),
	})
	if err != nil {
		return nil, grpcdbshared.MapGRPCError(err)
	}

	items := make([]bindingentity.Binding, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		mapped, mapErr := mapRecordingPolicyBinding(item)
		if mapErr != nil {
			return nil, mapErr
		}
		items = append(items, mapped)
	}
	return items, nil
}

func (r *Repository) UpsertRecordingPolicyBinding(ctx context.Context, rctx requestcontext.RequestContext, params bindingrepo.UpsertParams) (bindingentity.Binding, error) {
	resp, err := r.client.Media.UpsertRecordingPolicyBinding(ctx, &mediapb.UpsertRecordingPolicyBindingRequest{
		Context:           grpcdbshared.ToCommonRequestContext(rctx),
		ScopeKind:         params.ScopeKind,
		ScopeId:           params.ScopeID,
		RecordingPolicyId: params.RecordingPolicyID,
		RetentionDays:     optionalUint32(params.RetentionDays),
		CreatedByUserId:   rctx.UserID,
		UpdatedByUserId:   rctx.UserID,
	})
	if err != nil {
		return bindingentity.Binding{}, grpcdbshared.MapGRPCError(err)
	}
	return mapRecordingPolicyBinding(resp.GetBinding())
}

func (r *Repository) DeleteRecordingPolicyBinding(ctx context.Context, rctx requestcontext.RequestContext, scopeKind string, scopeID uint64) (bool, error) {
	resp, err := r.client.Media.DeleteRecordingPolicyBinding(ctx, &mediapb.DeleteRecordingPolicyBindingRequest{
		Context:   grpcdbshared.ToCommonRequestContext(rctx),
		ScopeKind: scopeKind,
		ScopeId:   scopeID,
	})
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetDeleted(), nil
}

func mapRecordingPolicyBinding(item *mediapb.RecordingPolicyBinding) (bindingentity.Binding, error) {
	if item == nil {
		return bindingentity.Binding{}, fmt.Errorf("missing recording policy binding in response")
	}
	return bindingentity.Binding{
		ID:                item.GetId(),
		ScopeKind:         item.GetScopeKind(),
		ScopeID:           item.GetScopeId(),
		RecordingPolicyID: item.GetRecordingPolicyId(),
		RetentionDays:     item.GetRetentionDays(),
		CreatedBy:         item.GetCreatedByUserId(),
		UpdatedBy:         item.GetUpdatedByUserId(),
		CreatedAt:         grpcdbshared.TsToTime(item.GetCreatedAt()),
		UpdatedAt:         grpcdbshared.TsToTime(item.GetUpdatedAt()),
	}, nil
}

func optionalUint32(value uint32) *uint32 {
	if value == 0 {
		return nil
	}
	return &value
}
