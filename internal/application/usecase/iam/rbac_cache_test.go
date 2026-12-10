package iam

import (
	"context"
	"errors"
	"slices"
	"testing"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	permissionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/permission"
	rolepermissionentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role_permission"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	userentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

type rbacCacheSpy struct {
	invalidated    [][]uint64
	invalidateAlls int
}

func (s *rbacCacheSpy) InvalidateRoles(roleIDs ...uint64) {
	s.invalidated = append(s.invalidated, append([]uint64(nil), roleIDs...))
}

func (s *rbacCacheSpy) InvalidateAll() {
	s.invalidateAlls++
}

type userRepoRBACSpy struct {
	getFn    func(context.Context, requestcontext.RequestContext, uint64) (userentity.User, error)
	updateFn func(context.Context, requestcontext.RequestContext, uint64, userentity.UserPatch) (userentity.User, error)
}

func (s userRepoRBACSpy) ListUsers(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, status.EntityStatus, bool) ([]userentity.User, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}

func (s userRepoRBACSpy) GetUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (userentity.User, error) {
	if s.getFn != nil {
		return s.getFn(ctx, rctx, userID)
	}
	return userentity.User{}, nil
}

func (s userRepoRBACSpy) CreateUser(context.Context, requestcontext.RequestContext, userentity.User, string) (userentity.User, error) {
	return userentity.User{}, nil
}

func (s userRepoRBACSpy) UpdateUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64, patch userentity.UserPatch) (userentity.User, error) {
	if s.updateFn != nil {
		return s.updateFn(ctx, rctx, userID, patch)
	}
	return userentity.User{}, nil
}

func (s userRepoRBACSpy) DeleteUser(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
	return true, nil
}

type permissionRepoRBACSpy struct {
	updateFn func(context.Context, requestcontext.RequestContext, uint64, permissionentity.PermissionPatch) (permissionentity.Permission, error)
	deleteFn func(context.Context, requestcontext.RequestContext, uint64) (bool, error)
}

func (s permissionRepoRBACSpy) ListPermissions(context.Context, requestcontext.RequestContext, pagination.Pagination, status.EntityStatus) ([]permissionentity.Permission, pagination.Meta, error) {
	return nil, pagination.Meta{}, nil
}

func (s permissionRepoRBACSpy) GetPermission(context.Context, requestcontext.RequestContext, uint64) (permissionentity.Permission, error) {
	return permissionentity.Permission{}, nil
}

func (s permissionRepoRBACSpy) CreatePermission(context.Context, requestcontext.RequestContext, permissionentity.Permission) (permissionentity.Permission, error) {
	return permissionentity.Permission{}, nil
}

func (s permissionRepoRBACSpy) UpdatePermission(ctx context.Context, rctx requestcontext.RequestContext, permissionID uint64, patch permissionentity.PermissionPatch) (permissionentity.Permission, error) {
	if s.updateFn != nil {
		return s.updateFn(ctx, rctx, permissionID, patch)
	}
	return permissionentity.Permission{}, nil
}

func (s permissionRepoRBACSpy) DeletePermission(ctx context.Context, rctx requestcontext.RequestContext, permissionID uint64) (bool, error) {
	if s.deleteFn != nil {
		return s.deleteFn(ctx, rctx, permissionID)
	}
	return true, nil
}

type rolePermissionRepoRBACSpy struct {
	listFn                   func(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, uint64) ([]rolepermissionentity.RolePermission, pagination.Meta, error)
	getFn                    func(context.Context, requestcontext.RequestContext, uint64) (rolepermissionentity.RolePermission, error)
	createFn                 func(context.Context, requestcontext.RequestContext, uint64, uint64, uint64) (rolepermissionentity.RolePermission, error)
	updateFn                 func(context.Context, requestcontext.RequestContext, uint64, rolepermissionentity.RolePermissionPatch) (rolepermissionentity.RolePermission, error)
	deleteFn                 func(context.Context, requestcontext.RequestContext, uint64) (bool, error)
	listPermissionsForRoleFn func(context.Context, requestcontext.RequestContext, uint64) (map[string]struct{}, error)
}

func (s rolePermissionRepoRBACSpy) ListRolePermissions(ctx context.Context, rctx requestcontext.RequestContext, p pagination.Pagination, roleID uint64, permissionID uint64) ([]rolepermissionentity.RolePermission, pagination.Meta, error) {
	if s.listFn != nil {
		return s.listFn(ctx, rctx, p, roleID, permissionID)
	}
	return nil, pagination.Meta{}, nil
}

func (s rolePermissionRepoRBACSpy) GetRolePermission(ctx context.Context, rctx requestcontext.RequestContext, rolePermissionID uint64) (rolepermissionentity.RolePermission, error) {
	if s.getFn != nil {
		return s.getFn(ctx, rctx, rolePermissionID)
	}
	return rolepermissionentity.RolePermission{}, nil
}

func (s rolePermissionRepoRBACSpy) CreateRolePermission(ctx context.Context, rctx requestcontext.RequestContext, roleID, permissionID, grantedBy uint64) (rolepermissionentity.RolePermission, error) {
	if s.createFn != nil {
		return s.createFn(ctx, rctx, roleID, permissionID, grantedBy)
	}
	return rolepermissionentity.RolePermission{}, nil
}

func (s rolePermissionRepoRBACSpy) UpdateRolePermission(ctx context.Context, rctx requestcontext.RequestContext, rolePermissionID uint64, patch rolepermissionentity.RolePermissionPatch) (rolepermissionentity.RolePermission, error) {
	if s.updateFn != nil {
		return s.updateFn(ctx, rctx, rolePermissionID, patch)
	}
	return rolepermissionentity.RolePermission{}, nil
}

func (s rolePermissionRepoRBACSpy) DeleteRolePermission(ctx context.Context, rctx requestcontext.RequestContext, rolePermissionID uint64) (bool, error) {
	if s.deleteFn != nil {
		return s.deleteFn(ctx, rctx, rolePermissionID)
	}
	return true, nil
}

func (s rolePermissionRepoRBACSpy) ListPermissionsForRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (map[string]struct{}, error) {
	if s.listPermissionsForRoleFn != nil {
		return s.listPermissionsForRoleFn(ctx, rctx, roleID)
	}
	return map[string]struct{}{}, nil
}

func TestUsecase_UpdateUser_InvalidatesPreviousAndCurrentRoleCaches(t *testing.T) {
	cache := &rbacCacheSpy{}
	newRoleID := uint64(4)

	uc := Usecase{
		Users: userRepoRBACSpy{
			getFn: func(context.Context, requestcontext.RequestContext, uint64) (userentity.User, error) {
				return userentity.User{ID: 7, RoleID: 2}, nil
			},
			updateFn: func(context.Context, requestcontext.RequestContext, uint64, userentity.UserPatch) (userentity.User, error) {
				return userentity.User{ID: 7, RoleID: newRoleID}, nil
			},
		},
		Roles:           roleRepoSpy{},
		RolePermissions: newFullAccessRolePermissionsSpy(),
		RBACCache:       cache,
	}

	_, err := uc.UpdateUser(context.Background(), requestcontext.RequestContext{RoleID: 99}, 7, userentity.UserPatch{RoleID: &newRoleID})
	if err != nil {
		t.Fatalf("UpdateUser error: %v", err)
	}

	if len(cache.invalidated) != 1 {
		t.Fatalf("invalidations=%d", len(cache.invalidated))
	}
	if got, want := cache.invalidated[0], []uint64{2, 4}; !slices.Equal(got, want) {
		t.Fatalf("invalidated roles mismatch\nwant: %#v\ngot:  %#v", want, got)
	}
}

func TestUsecase_CreateRolePermission_InvalidatesRoleCache(t *testing.T) {
	cache := &rbacCacheSpy{}

	uc := Usecase{
		RolePermissions: rolePermissionRepoRBACSpy{
			createFn: func(context.Context, requestcontext.RequestContext, uint64, uint64, uint64) (rolepermissionentity.RolePermission, error) {
				return rolepermissionentity.RolePermission{ID: 9, RoleID: 3, PermissionID: 12}, nil
			},
		},
		RBACCache: cache,
	}

	_, err := uc.CreateRolePermission(context.Background(), requestcontext.RequestContext{}, 3, 12, 7)
	if err != nil {
		t.Fatalf("CreateRolePermission error: %v", err)
	}

	if len(cache.invalidated) != 1 {
		t.Fatalf("invalidations=%d", len(cache.invalidated))
	}
	if got, want := cache.invalidated[0], []uint64{3}; !slices.Equal(got, want) {
		t.Fatalf("invalidated roles mismatch\nwant: %#v\ngot:  %#v", want, got)
	}
}

func TestUsecase_UpdateRolePermission_InvalidatesPreviousAndCurrentRoles(t *testing.T) {
	cache := &rbacCacheSpy{}
	newRoleID := uint64(8)

	uc := Usecase{
		RolePermissions: rolePermissionRepoRBACSpy{
			getFn: func(context.Context, requestcontext.RequestContext, uint64) (rolepermissionentity.RolePermission, error) {
				return rolepermissionentity.RolePermission{ID: 5, RoleID: 6, PermissionID: 11}, nil
			},
			updateFn: func(context.Context, requestcontext.RequestContext, uint64, rolepermissionentity.RolePermissionPatch) (rolepermissionentity.RolePermission, error) {
				return rolepermissionentity.RolePermission{ID: 5, RoleID: newRoleID, PermissionID: 11}, nil
			},
		},
		RBACCache: cache,
	}

	_, err := uc.UpdateRolePermission(context.Background(), requestcontext.RequestContext{}, 5, rolepermissionentity.RolePermissionPatch{RoleID: &newRoleID})
	if err != nil {
		t.Fatalf("UpdateRolePermission error: %v", err)
	}

	if len(cache.invalidated) != 1 {
		t.Fatalf("invalidations=%d", len(cache.invalidated))
	}
	if got, want := cache.invalidated[0], []uint64{6, 8}; !slices.Equal(got, want) {
		t.Fatalf("invalidated roles mismatch\nwant: %#v\ngot:  %#v", want, got)
	}
}

func TestUsecase_DeleteRolePermission_InvalidatesPreviousRole(t *testing.T) {
	cache := &rbacCacheSpy{}

	uc := Usecase{
		RolePermissions: rolePermissionRepoRBACSpy{
			getFn: func(context.Context, requestcontext.RequestContext, uint64) (rolepermissionentity.RolePermission, error) {
				return rolepermissionentity.RolePermission{ID: 5, RoleID: 6, PermissionID: 11}, nil
			},
			deleteFn: func(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
				return true, nil
			},
		},
		RBACCache: cache,
	}

	deleted, err := uc.DeleteRolePermission(context.Background(), requestcontext.RequestContext{}, 5)
	if err != nil {
		t.Fatalf("DeleteRolePermission error: %v", err)
	}
	if !deleted {
		t.Fatalf("expected delete to succeed")
	}

	if len(cache.invalidated) != 1 {
		t.Fatalf("invalidations=%d", len(cache.invalidated))
	}
	if got, want := cache.invalidated[0], []uint64{6}; !slices.Equal(got, want) {
		t.Fatalf("invalidated roles mismatch\nwant: %#v\ngot:  %#v", want, got)
	}
}

func TestUsecase_UpdatePermission_InvalidatesAffectedRolesAcrossPages(t *testing.T) {
	cache := &rbacCacheSpy{}
	description := "updated"

	uc := Usecase{
		Permissions: permissionRepoRBACSpy{
			updateFn: func(context.Context, requestcontext.RequestContext, uint64, permissionentity.PermissionPatch) (permissionentity.Permission, error) {
				return permissionentity.Permission{ID: 10, Permission: "access_control.read", Description: description, Status: status.EntityStatusActive}, nil
			},
		},
		RolePermissions: rolePermissionRepoRBACSpy{
			listFn: func(_ context.Context, _ requestcontext.RequestContext, p pagination.Pagination, roleID uint64, permissionID uint64) ([]rolepermissionentity.RolePermission, pagination.Meta, error) {
				if roleID != 0 || permissionID != 10 {
					t.Fatalf("unexpected filters roleID=%d permissionID=%d", roleID, permissionID)
				}
				switch p.Page {
				case 1:
					return []rolepermissionentity.RolePermission{
						{RoleID: 2, PermissionID: 10},
						{RoleID: 1, PermissionID: 10},
					}, pagination.Meta{Page: 1, PerPage: p.PerPage, Total: 3}, nil
				case 2:
					return []rolepermissionentity.RolePermission{
						{RoleID: 3, PermissionID: 10},
					}, pagination.Meta{Page: 2, PerPage: p.PerPage, Total: 3}, nil
				default:
					return nil, pagination.Meta{Page: p.Page, PerPage: p.PerPage, Total: 3}, nil
				}
			},
		},
		RBACCache: cache,
	}

	_, err := uc.UpdatePermission(context.Background(), requestcontext.RequestContext{}, 10, permissionentity.PermissionPatch{Description: &description})
	if err != nil {
		t.Fatalf("UpdatePermission error: %v", err)
	}

	if len(cache.invalidated) != 1 {
		t.Fatalf("invalidations=%d", len(cache.invalidated))
	}
	if got, want := cache.invalidated[0], []uint64{1, 2, 3}; !slices.Equal(got, want) {
		t.Fatalf("invalidated roles mismatch\nwant: %#v\ngot:  %#v", want, got)
	}
	if cache.invalidateAlls != 0 {
		t.Fatalf("unexpected full invalidation count=%d", cache.invalidateAlls)
	}
}

func TestUsecase_DeletePermission_InvalidatesAllWhenAffectedRolesLookupFails(t *testing.T) {
	cache := &rbacCacheSpy{}

	uc := Usecase{
		Permissions: permissionRepoRBACSpy{
			deleteFn: func(context.Context, requestcontext.RequestContext, uint64) (bool, error) {
				return true, nil
			},
		},
		RolePermissions: rolePermissionRepoRBACSpy{
			listFn: func(context.Context, requestcontext.RequestContext, pagination.Pagination, uint64, uint64) ([]rolepermissionentity.RolePermission, pagination.Meta, error) {
				return nil, pagination.Meta{}, errors.New("lookup failed")
			},
		},
		RBACCache: cache,
	}

	deleted, err := uc.DeletePermission(context.Background(), requestcontext.RequestContext{}, 10)
	if err != nil {
		t.Fatalf("DeletePermission error: %v", err)
	}
	if !deleted {
		t.Fatalf("expected delete to succeed")
	}
	if cache.invalidateAlls != 1 {
		t.Fatalf("invalidateAlls=%d", cache.invalidateAlls)
	}
	if len(cache.invalidated) != 0 {
		t.Fatalf("unexpected targeted invalidations=%d", len(cache.invalidated))
	}
}
