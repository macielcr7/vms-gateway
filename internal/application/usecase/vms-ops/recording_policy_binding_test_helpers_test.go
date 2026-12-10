package vmsops

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	bindingentity "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/recording_policy_binding"
	bindingrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_policy_binding"
)

type recordingPolicyBindingRepoSpy struct {
	items     []bindingentity.Binding
	listErr   error
	upsertErr error
	deleteErr error
	upserts   []bindingrepo.UpsertParams
	deletes   []struct {
		scopeKind string
		scopeID   uint64
	}
}

func (s *recordingPolicyBindingRepoSpy) ListRecordingPolicyBindings(_ context.Context, _ requestcontext.RequestContext, filter bindingrepo.ListFilter) ([]bindingentity.Binding, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	out := make([]bindingentity.Binding, 0, len(s.items))
	for _, item := range s.items {
		if item.ScopeKind != filter.ScopeKind {
			continue
		}
		for _, scopeID := range filter.ScopeIDs {
			if item.ScopeID == scopeID {
				out = append(out, item)
				break
			}
		}
	}
	return out, nil
}

func (s *recordingPolicyBindingRepoSpy) UpsertRecordingPolicyBinding(_ context.Context, _ requestcontext.RequestContext, params bindingrepo.UpsertParams) (bindingentity.Binding, error) {
	if s.upsertErr != nil {
		return bindingentity.Binding{}, s.upsertErr
	}
	s.upserts = append(s.upserts, params)
	item := bindingentity.Binding{
		ID:                uint64(len(s.upserts)),
		ScopeKind:         params.ScopeKind,
		ScopeID:           params.ScopeID,
		RecordingPolicyID: params.RecordingPolicyID,
		RetentionDays:     params.RetentionDays,
	}
	for index := range s.items {
		if s.items[index].ScopeKind == params.ScopeKind && s.items[index].ScopeID == params.ScopeID {
			item.ID = s.items[index].ID
			s.items[index] = item
			return item, nil
		}
	}
	s.items = append(s.items, item)
	return item, nil
}

func (s *recordingPolicyBindingRepoSpy) DeleteRecordingPolicyBinding(_ context.Context, _ requestcontext.RequestContext, scopeKind string, scopeID uint64) (bool, error) {
	if s.deleteErr != nil {
		return false, s.deleteErr
	}
	s.deletes = append(s.deletes, struct {
		scopeKind string
		scopeID   uint64
	}{scopeKind: scopeKind, scopeID: scopeID})
	for index := range s.items {
		if s.items[index].ScopeKind == scopeKind && s.items[index].ScopeID == scopeID {
			s.items = append(append([]bindingentity.Binding{}, s.items[:index]...), s.items[index+1:]...)
			break
		}
	}
	return true, nil
}
