package iam

import (
	"context"
	"errors"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	roleentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	userentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

func TestUsers_GetUser_UnavailableWhenNilRepo(t *testing.T) {
	uc := Usecase{}
	_, err := uc.GetUser(context.Background(), requestcontext.RequestContext{}, 1)
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestUsers_GetOwnUser_DoesNotRequireManageableRole(t *testing.T) {
	uc := Usecase{
		Users: userRepoSpy{
			getFn: func(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (userentity.User, error) {
				if userID != 4 {
					t.Fatalf("userID=%d", userID)
				}
				return userentity.User{ID: userID, RoleID: 4, CondominiumID: 1, Status: status.EntityStatusActive}, nil
			},
		},
		Roles: roleRepoSpy{
			getFn: func(context.Context, requestcontext.RequestContext, uint64) (roleentity.Role, error) {
				t.Fatalf("self profile lookup must not require role manageability")
				return roleentity.Role{}, nil
			},
		},
		RolePermissions: rolePermissionRepoRBACSpy{
			listPermissionsForRoleFn: func(context.Context, requestcontext.RequestContext, uint64) (map[string]struct{}, error) {
				return map[string]struct{}{"dvrs.read": {}}, nil
			},
		},
	}

	found, err := uc.GetOwnUser(context.Background(), requestcontext.RequestContext{UserID: 4, RoleID: 4, CondominiumID: 1}, 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if found.ID != 4 || found.CondominiumID != 1 {
		t.Fatalf("unexpected user: %#v", found)
	}
}

func TestUsers_GetOwnUser_ForbidsOtherUser(t *testing.T) {
	uc := Usecase{Users: userRepoSpy{}}

	_, err := uc.GetOwnUser(context.Background(), requestcontext.RequestContext{UserID: 4, RoleID: 4, CondominiumID: 1}, 5)
	if !errors.Is(err, interfaces.ErrForbidden) {
		t.Fatalf("err=%v want forbidden", err)
	}
}

type userRepoSpy struct {
	getFn    func(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (userentity.User, error)
	updateFn func(ctx context.Context, rctx requestcontext.RequestContext, userID uint64, patch userentity.UserPatch) (userentity.User, error)
}

func (s userRepoSpy) ListUsers(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, roleID uint64, st status.EntityStatus, delegatedAssignableOnly bool) ([]userentity.User, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}

func (s userRepoSpy) GetUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (userentity.User, error) {
	if s.getFn != nil {
		return s.getFn(ctx, rctx, userID)
	}
	return userentity.User{ID: userID, RoleID: 2, Status: status.EntityStatusActive}, nil
}

func (s userRepoSpy) CreateUser(ctx context.Context, rctx requestcontext.RequestContext, in userentity.User, password string) (userentity.User, error) {
	return userentity.User{}, nil
}

func (s userRepoSpy) UpdateUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64, patch userentity.UserPatch) (userentity.User, error) {
	if s.updateFn != nil {
		return s.updateFn(ctx, rctx, userID, patch)
	}
	return userentity.User{ID: userID}, nil
}

func (s userRepoSpy) DeleteUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (bool, error) {
	return true, nil
}

type activityLogRepoSpy struct {
	inputs []activitylogrepo.CreateInput
}

func (s *activityLogRepoSpy) Create(ctx context.Context, rctx requestcontext.RequestContext, input activitylogrepo.CreateInput) (uint64, error) {
	s.inputs = append(s.inputs, input)
	return 1, nil
}

func (s *activityLogRepoSpy) List(ctx context.Context, rctx requestcontext.RequestContext, filter activitylogrepo.ListFilter, p pagination.Pagination) ([]activitylogrepo.ActivityLog, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}

func TestUsers_UpdateUser_AuditsPasswordChange(t *testing.T) {
	logs := &activityLogRepoSpy{}
	password := "new-secret"
	uc := Usecase{
		Users:           userRepoSpy{},
		Roles:           roleRepoSpy{},
		RolePermissions: newFullAccessRolePermissionsSpy(),
		ActivityLogs:    logs,
	}

	_, err := uc.UpdateUser(context.Background(), requestcontext.RequestContext{UserID: 7, RoleID: 99}, 7, userentity.UserPatch{Password: &password})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(logs.inputs) != 1 {
		t.Fatalf("expected 1 audit log, got %d", len(logs.inputs))
	}
	if logs.inputs[0].Action != "auth.password.changed" {
		t.Fatalf("action=%s", logs.inputs[0].Action)
	}
}

func TestUsers_UpdateOwnPassword_DoesNotRequireManageableRole(t *testing.T) {
	logs := &activityLogRepoSpy{}
	password := "new-secret"
	var capturedPatch userentity.UserPatch
	uc := Usecase{
		Users: userRepoSpy{
			getFn: func(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (userentity.User, error) {
				return userentity.User{ID: userID, RoleID: 4, CondominiumID: 1, Status: status.EntityStatusActive}, nil
			},
			updateFn: func(ctx context.Context, rctx requestcontext.RequestContext, userID uint64, patch userentity.UserPatch) (userentity.User, error) {
				capturedPatch = patch
				return userentity.User{ID: userID, RoleID: 4, CondominiumID: 1, Status: status.EntityStatusActive}, nil
			},
		},
		Roles: roleRepoSpy{
			getFn: func(context.Context, requestcontext.RequestContext, uint64) (roleentity.Role, error) {
				t.Fatalf("own password update must not require role manageability")
				return roleentity.Role{}, nil
			},
		},
		RolePermissions: rolePermissionRepoRBACSpy{
			listPermissionsForRoleFn: func(context.Context, requestcontext.RequestContext, uint64) (map[string]struct{}, error) {
				return map[string]struct{}{"dvrs.read": {}}, nil
			},
		},
		ActivityLogs: logs,
	}

	updated, err := uc.UpdateOwnPassword(context.Background(), requestcontext.RequestContext{UserID: 4, RoleID: 4, CondominiumID: 1}, 4, 42, password)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updated.ID != 4 {
		t.Fatalf("updated.ID=%d", updated.ID)
	}
	if capturedPatch.Password == nil || *capturedPatch.Password != password || capturedPatch.PasswordSessionID != 42 {
		t.Fatalf("password patch was not forwarded")
	}
	if capturedPatch.ForcePasswordChange == nil || *capturedPatch.ForcePasswordChange {
		t.Fatalf("force_password_change patch=%v", capturedPatch.ForcePasswordChange)
	}
	if len(logs.inputs) != 1 || logs.inputs[0].Action != "auth.password.changed" {
		t.Fatalf("unexpected audit logs: %#v", logs.inputs)
	}
}
