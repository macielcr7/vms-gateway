package iam

import (
	"context"
	"encoding/json"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

func (u Usecase) ListUsers(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, roleID uint64, status status.EntityStatus) ([]user.User, pagination.Meta, error) {
	if u.Users == nil {
		return nil, pagination.Meta{}, interfaces.ErrUnavailable
	}
	scope, err := u.loadDelegatedAdminScope(ctx, rctx)
	if err != nil {
		return nil, pagination.Meta{}, err
	}
	return u.Users.ListUsers(ctx, rctx, p, roleID, status, scope.restricted)
}

func (u Usecase) GetUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (user.User, error) {
	if u.Users == nil {
		return user.User{}, interfaces.ErrUnavailable
	}
	return u.ensureUserManageable(ctx, rctx, userID)
}

func (u Usecase) GetOwnUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (user.User, error) {
	if u.Users == nil {
		return user.User{}, interfaces.ErrUnavailable
	}
	if userID == 0 || rctx.UserID == 0 {
		return user.User{}, interfaces.ErrUnauthorized
	}
	if rctx.UserID != userID {
		return user.User{}, interfaces.ErrForbidden
	}
	return u.Users.GetUser(ctx, rctx, userID)
}

func (u Usecase) CreateUser(ctx context.Context, rctx requestcontext.RequestContext, in user.User, password string) (user.User, error) {
	if u.Users == nil {
		return user.User{}, interfaces.ErrUnavailable
	}
	if err := in.Validate(); err != nil {
		return user.User{}, interfaces.ErrInvalidArgument
	}
	if err := u.EnsureRoleAssignable(ctx, rctx, in.RoleID); err != nil {
		return user.User{}, err
	}
	return u.Users.CreateUser(ctx, rctx, in, password)
}

func (u Usecase) UpdateUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64, patch user.UserPatch) (user.User, error) {
	if u.Users == nil {
		return user.User{}, interfaces.ErrUnavailable
	}

	var previousRoleID uint64
	preciseRoleLookup := false
	current, err := u.ensureUserManageable(ctx, rctx, userID)
	if err != nil {
		return user.User{}, err
	}
	previousRoleID = current.RoleID
	preciseRoleLookup = true
	if patch.RoleID != nil {
		if err := u.EnsureRoleAssignable(ctx, rctx, *patch.RoleID); err != nil {
			return user.User{}, err
		}
	}

	updated, err := u.Users.UpdateUser(ctx, rctx, userID, patch)
	if err != nil {
		return user.User{}, err
	}

	if patch.RoleID != nil {
		if preciseRoleLookup {
			u.invalidateRBACRoles(previousRoleID, updated.RoleID)
		} else {
			u.invalidateAllRBAC()
		}
	}

	if patch.Password != nil {
		action := "auth.password.reset_admin"
		if rctx.UserID != 0 && rctx.UserID == userID {
			action = "auth.password.changed"
		}
		u.recordUserPasswordAudit(ctx, rctx, userID, action)
	}

	return updated, nil
}

func (u Usecase) UpdateOwnPassword(ctx context.Context, rctx requestcontext.RequestContext, userID uint64, password string) (user.User, error) {
	if u.Users == nil {
		return user.User{}, interfaces.ErrUnavailable
	}
	if userID == 0 || rctx.UserID == 0 {
		return user.User{}, interfaces.ErrUnauthorized
	}
	if rctx.UserID != userID {
		return user.User{}, interfaces.ErrForbidden
	}
	if _, err := u.Users.GetUser(ctx, rctx, userID); err != nil {
		return user.User{}, err
	}

	forcePasswordChange := false
	updated, err := u.Users.UpdateUser(ctx, rctx, userID, user.UserPatch{
		Password:            &password,
		ForcePasswordChange: &forcePasswordChange,
	})
	if err != nil {
		return user.User{}, err
	}

	u.recordUserPasswordAudit(ctx, rctx, userID, "auth.password.changed")
	return updated, nil
}

func (u Usecase) DeleteUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (bool, error) {
	if u.Users == nil {
		return false, interfaces.ErrUnavailable
	}
	if _, err := u.ensureUserManageable(ctx, rctx, userID); err != nil {
		return false, err
	}
	return u.Users.DeleteUser(ctx, rctx, userID)
}

func (u Usecase) recordUserPasswordAudit(ctx context.Context, rctx requestcontext.RequestContext, userID uint64, action string) {
	if u.ActivityLogs == nil {
		return
	}
	detailsJSON := mustMarshalAuditDetails(map[string]any{
		"actor_user_id":  rctx.UserID,
		"target_user_id": userID,
	})
	_, _ = u.ActivityLogs.Create(ctx, rctx, activitylogrepo.CreateInput{
		UserID:       userID,
		Action:       action,
		ResourceType: "user",
		ResourceID:   userID,
		DetailsJSON:  detailsJSON,
		IPAddress:    rctx.IP,
		UserAgent:    rctx.UserAgent,
	})
}

func mustMarshalAuditDetails(v map[string]any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(raw)
}
