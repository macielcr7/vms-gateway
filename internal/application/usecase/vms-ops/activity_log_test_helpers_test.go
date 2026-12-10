package vmsops

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type activityLogRepoSpy struct {
	inputs []activitylogrepo.CreateInput
}

func (s *activityLogRepoSpy) Create(_ context.Context, _ requestcontext.RequestContext, input activitylogrepo.CreateInput) (uint64, error) {
	s.inputs = append(s.inputs, input)
	return uint64(len(s.inputs)), nil
}

func (s *activityLogRepoSpy) List(context.Context, requestcontext.RequestContext, activitylogrepo.ListFilter, pagination.Pagination) ([]activitylogrepo.ActivityLog, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}
