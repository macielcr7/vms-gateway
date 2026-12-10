package iam

import (
	"context"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	roleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type roleRepoSpy struct {
	getFn func(context.Context, requestcontext.RequestContext, uint64) (roleentity.Role, error)
}

func (s roleRepoSpy) ListRoles(context.Context, requestcontext.RequestContext, pagination.Pagination, iamstatus.EntityStatus, bool) ([]roleentity.Role, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}

func (s roleRepoSpy) GetRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (roleentity.Role, error) {
	if s.getFn != nil {
		return s.getFn(ctx, rctx, roleID)
	}
	return roleentity.Role{
		ID:                  roleID,
		Status:              iamstatus.EntityStatusActive,
		DelegatedAssignable: true,
	}, nil
}

func (s roleRepoSpy) CreateRole(context.Context, requestcontext.RequestContext, roleentity.Role) (roleentity.Role, error) {
	return roleentity.Role{}, nil
}

func (s roleRepoSpy) UpdateRole(context.Context, requestcontext.RequestContext, uint64, roleentity.RolePatch) (roleentity.Role, error) {
	return roleentity.Role{}, nil
}

func (s roleRepoSpy) DeleteRole(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	return false, nil
}

func newFullAccessRolePermissionsSpy() rolePermissionRepoRBACSpy {
	return rolePermissionRepoRBACSpy{
		listPermissionsForRoleFn: func(context.Context, requestcontext.RequestContext, uint64) (map[string]struct{}, error) {
			return map[string]struct{}{
				"access_control.write": {},
			}, nil
		},
	}
}
