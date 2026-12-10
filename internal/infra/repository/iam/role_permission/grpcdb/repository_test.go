package grpcdb

import (
	"context"
	"slices"
	"testing"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/grpc"
)

func TestRepository_ListPermissionsForRole_PaginatesAndSkipsInactivePermissions(t *testing.T) {
	t.Parallel()

	var rolePermissionPages []uint32
	var permissionPages []uint32
	var permissionStatuses []iampb.EntityStatus

	repo := New(&grpcdbshared.Client{
		IAM: fakeIAMClient{
			listRolePermissionsFn: func(_ context.Context, in *iampb.ListRolePermissionsRequest, _ ...grpc.CallOption) (*iampb.ListRolePermissionsResponse, error) {
				rolePermissionPages = append(rolePermissionPages, in.GetPagination().GetPage())
				if in.GetRoleId() != 7 {
					t.Fatalf("unexpected role id %d", in.GetRoleId())
				}

				switch in.GetPagination().GetPage() {
				case 1:
					return &iampb.ListRolePermissionsResponse{
						Items: []*iampb.RolePermission{
							{PermissionId: 11},
							{PermissionId: 22},
						},
						Meta: &iampb.PaginationMeta{Page: 1, PerPage: 2, Total: 4},
					}, nil
				case 2:
					return &iampb.ListRolePermissionsResponse{
						Items: []*iampb.RolePermission{
							{PermissionId: 22},
							{PermissionId: 33},
						},
						Meta: &iampb.PaginationMeta{Page: 2, PerPage: 2, Total: 4},
					}, nil
				default:
					t.Fatalf("unexpected role_permissions page %d", in.GetPagination().GetPage())
					return nil, nil
				}
			},
			listPermissionsFn: func(_ context.Context, in *iampb.ListPermissionsRequest, _ ...grpc.CallOption) (*iampb.ListPermissionsResponse, error) {
				permissionPages = append(permissionPages, in.GetPagination().GetPage())
				permissionStatuses = append(permissionStatuses, in.GetStatus())

				switch in.GetPagination().GetPage() {
				case 1:
					return &iampb.ListPermissionsResponse{
						Items: []*iampb.Permission{
							{Id: 11, Permission: "access_control.read", Status: iampb.EntityStatus_ENTITY_STATUS_ACTIVE},
							{Id: 90, Permission: "ignored.permission", Status: iampb.EntityStatus_ENTITY_STATUS_ACTIVE},
						},
						Meta: &iampb.PaginationMeta{Page: 1, PerPage: 2, Total: 4},
					}, nil
				case 2:
					return &iampb.ListPermissionsResponse{
						Items: []*iampb.Permission{
							{Id: 22, Permission: "access_control.write", Status: iampb.EntityStatus_ENTITY_STATUS_INACTIVE},
							{Id: 33, Permission: "access_control.delete", Status: iampb.EntityStatus_ENTITY_STATUS_ACTIVE},
						},
						Meta: &iampb.PaginationMeta{Page: 2, PerPage: 2, Total: 4},
					}, nil
				default:
					t.Fatalf("unexpected permissions page %d", in.GetPagination().GetPage())
					return nil, nil
				}
			},
		},
	})

	got, err := repo.ListPermissionsForRole(context.Background(), requestcontext.RequestContext{}, 7)
	if err != nil {
		t.Fatalf("ListPermissionsForRole error: %v", err)
	}

	if !slices.Equal(rolePermissionPages, []uint32{1, 2}) {
		t.Fatalf("role_permissions pages mismatch: %#v", rolePermissionPages)
	}
	if !slices.Equal(permissionPages, []uint32{1, 2}) {
		t.Fatalf("permissions pages mismatch: %#v", permissionPages)
	}
	for _, status := range permissionStatuses {
		if status != iampb.EntityStatus_ENTITY_STATUS_ACTIVE {
			t.Fatalf("unexpected permission status filter %v", status)
		}
	}

	if len(got) != 2 {
		t.Fatalf("permissions count=%d", len(got))
	}
	if _, ok := got["access_control.read"]; !ok {
		t.Fatalf("missing active permission access_control.read")
	}
	if _, ok := got["access_control.delete"]; !ok {
		t.Fatalf("missing active permission access_control.delete")
	}
	if _, ok := got["access_control.write"]; ok {
		t.Fatalf("inactive permission should not be present")
	}
}

func TestRepository_ListPermissionsForRole_ShortCircuitsWhenRoleHasNoPermissions(t *testing.T) {
	t.Parallel()

	permissionCalls := 0

	repo := New(&grpcdbshared.Client{
		IAM: fakeIAMClient{
			listRolePermissionsFn: func(_ context.Context, in *iampb.ListRolePermissionsRequest, _ ...grpc.CallOption) (*iampb.ListRolePermissionsResponse, error) {
				if in.GetPagination().GetPage() != 1 {
					t.Fatalf("unexpected role_permissions page %d", in.GetPagination().GetPage())
				}
				return &iampb.ListRolePermissionsResponse{
					Items: nil,
					Meta:  &iampb.PaginationMeta{Page: 1, PerPage: listPermissionsForRolePerPage, Total: 0},
				}, nil
			},
			listPermissionsFn: func(context.Context, *iampb.ListPermissionsRequest, ...grpc.CallOption) (*iampb.ListPermissionsResponse, error) {
				permissionCalls++
				t.Fatalf("ListPermissions should not be called when there are no role permissions")
				return nil, nil
			},
		},
	})

	got, err := repo.ListPermissionsForRole(context.Background(), requestcontext.RequestContext{}, 7)
	if err != nil {
		t.Fatalf("ListPermissionsForRole error: %v", err)
	}
	if permissionCalls != 0 {
		t.Fatalf("unexpected ListPermissions calls=%d", permissionCalls)
	}
	if len(got) != 0 {
		t.Fatalf("expected empty permissions, got %#v", got)
	}
}

type fakeIAMClient struct {
	iampb.VmsDatabaseIamServiceClient
	listPermissionsFn     func(context.Context, *iampb.ListPermissionsRequest, ...grpc.CallOption) (*iampb.ListPermissionsResponse, error)
	listRolePermissionsFn func(context.Context, *iampb.ListRolePermissionsRequest, ...grpc.CallOption) (*iampb.ListRolePermissionsResponse, error)
}

func (f fakeIAMClient) ListPermissions(ctx context.Context, in *iampb.ListPermissionsRequest, opts ...grpc.CallOption) (*iampb.ListPermissionsResponse, error) {
	return f.listPermissionsFn(ctx, in, opts...)
}

func (f fakeIAMClient) ListRolePermissions(ctx context.Context, in *iampb.ListRolePermissionsRequest, opts ...grpc.CallOption) (*iampb.ListRolePermissionsResponse, error) {
	return f.listRolePermissionsFn(ctx, in, opts...)
}
