package iam

import (
	"context"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	serviceaccountentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/service_account"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	userentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
)

type delegatedAdminScope struct {
	restricted  bool
	permissions map[string]struct{}
}

func (u Usecase) loadDelegatedAdminScope(ctx context.Context, rctx requestcontext.RequestContext) (delegatedAdminScope, error) {
	if rctx.RoleID == 0 {
		return delegatedAdminScope{}, interfaces.ErrUnauthorized
	}
	if u.RolePermissions == nil {
		return delegatedAdminScope{}, interfaces.ErrUnavailable
	}
	perms, err := u.RolePermissions.ListPermissionsForRole(ctx, rctx, rctx.RoleID)
	if err != nil {
		return delegatedAdminScope{}, err
	}
	scope := delegatedAdminScope{permissions: perms}
	scope.restricted = !scope.hasAny("access_control.read", "access_control.write", "access_control.delete")
	return scope, nil
}

func (s delegatedAdminScope) hasAny(values ...string) bool {
	for _, value := range values {
		if _, ok := s.permissions[value]; ok {
			return true
		}
	}
	return false
}

// EnsureRoleAssignable checks whether the caller may assign the current role.
func (u Usecase) EnsureRoleAssignable(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) error {
	if roleID == 0 {
		return interfaces.ErrInvalidArgument
	}
	if u.Roles == nil {
		return interfaces.ErrUnavailable
	}
	roleItem, err := u.Roles.GetRole(ctx, rctx, roleID)
	if err != nil {
		return err
	}
	if roleItem.Status != iamstatus.EntityStatusActive {
		return interfaces.ErrInvalidArgument
	}
	scope, err := u.loadDelegatedAdminScope(ctx, rctx)
	if err != nil {
		return err
	}
	if scope.restricted && !roleItem.DelegatedAssignable {
		return interfaces.ErrForbidden
	}
	return nil
}

func (u Usecase) ensureRoleManageable(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) error {
	if roleID == 0 {
		return interfaces.ErrInvalidArgument
	}
	if u.Roles == nil {
		return interfaces.ErrUnavailable
	}
	roleItem, err := u.Roles.GetRole(ctx, rctx, roleID)
	if err != nil {
		return err
	}
	scope, err := u.loadDelegatedAdminScope(ctx, rctx)
	if err != nil {
		return err
	}
	if scope.restricted && !roleItem.DelegatedAssignable {
		return interfaces.ErrForbidden
	}
	return nil
}

func (u Usecase) ensureUserManageable(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (userentity.User, error) {
	if userID == 0 {
		return userentity.User{}, interfaces.ErrInvalidArgument
	}
	if u.Users == nil {
		return userentity.User{}, interfaces.ErrUnavailable
	}
	item, err := u.Users.GetUser(ctx, rctx, userID)
	if err != nil {
		return userentity.User{}, err
	}
	if err := u.ensureRoleManageable(ctx, rctx, item.RoleID); err != nil {
		return userentity.User{}, err
	}
	return item, nil
}

func (u Usecase) ensureServiceAccountManageable(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64) (serviceaccountentity.ServiceAccount, error) {
	if serviceAccountID == 0 {
		return serviceaccountentity.ServiceAccount{}, interfaces.ErrInvalidArgument
	}
	if u.ServiceAccounts == nil {
		return serviceaccountentity.ServiceAccount{}, interfaces.ErrUnavailable
	}
	item, err := u.ServiceAccounts.GetServiceAccount(ctx, rctx, serviceAccountID)
	if err != nil {
		return serviceaccountentity.ServiceAccount{}, err
	}
	if err := u.ensureRoleManageable(ctx, rctx, item.RoleID); err != nil {
		return serviceaccountentity.ServiceAccount{}, err
	}
	return item, nil
}
