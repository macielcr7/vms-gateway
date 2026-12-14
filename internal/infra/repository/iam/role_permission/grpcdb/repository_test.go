package grpcdb

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
)

func TestRepository_ListPermissionsForRole_CollectsKeyPages(t *testing.T) {
	t.Parallel()

	var cursors []uint64
	repo := New(&grpcdbshared.Client{IAM: fakeIAMClient{
		listActiveRolePermissionKeysFn: func(_ context.Context, in *iampb.ListActiveRolePermissionKeysRequest, _ ...grpc.CallOption) (*iampb.ListActiveRolePermissionKeysResponse, error) {
			if in.GetRoleId() != 7 || in.GetContext().GetRequestId() != "rbac-refresh" {
				t.Fatalf("unexpected request %v", in)
			}
			cursor := in.GetAfterPermissionId()
			cursors = append(cursors, cursor)
			switch cursor {
			case 0:
				return &iampb.ListActiveRolePermissionKeysResponse{
					PermissionKeys: []string{"access_control.read", "access_control.delete"}, NextAfterPermissionId: 43,
				}, nil
			case 43:
				return &iampb.ListActiveRolePermissionKeysResponse{
					PermissionKeys: []string{"access_control.write", "access_control.read"},
				}, nil
			default:
				t.Fatalf("unexpected cursor %d", cursor)
				return nil, nil
			}
		},
	}})

	got, err := repo.ListPermissionsForRole(t.Context(), requestcontext.RequestContext{RequestID: "rbac-refresh"}, 7)
	want := map[string]struct{}{"access_control.read": {}, "access_control.write": {}, "access_control.delete": {}}
	if err != nil || !maps.Equal(got, want) || !slices.Equal(cursors, []uint64{0, 43}) {
		t.Fatalf("permissions=%v, cursors=%v, err=%v", got, cursors, err)
	}
}

func TestRepository_ListPermissionsForRole_ReturnsErrorsWithoutFallback(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		code codes.Code
		want error
	}{
		{codes.InvalidArgument, interfaces.ErrInvalidArgument},
		{codes.PermissionDenied, interfaces.ErrForbidden},
		{codes.ResourceExhausted, interfaces.ErrUnavailable},
		{codes.Unavailable, interfaces.ErrUnavailable},
	} {
		t.Run(tt.code.String(), func(t *testing.T) {
			repo := New(&grpcdbshared.Client{IAM: fakeIAMClient{
				listActiveRolePermissionKeysFn: func(_ context.Context, in *iampb.ListActiveRolePermissionKeysRequest, _ ...grpc.CallOption) (*iampb.ListActiveRolePermissionKeysResponse, error) {
					if in.GetAfterPermissionId() == 0 {
						return &iampb.ListActiveRolePermissionKeysResponse{PermissionKeys: []string{"partial"}, NextAfterPermissionId: 42}, nil
					}
					return nil, status.Error(tt.code, "test error")
				},
				listRolePermissionsFn: func(context.Context, *iampb.ListRolePermissionsRequest, ...grpc.CallOption) (*iampb.ListRolePermissionsResponse, error) {
					t.Fatal("unexpected fallback")
					return nil, nil
				},
			}})
			got, err := repo.ListPermissionsForRole(t.Context(), requestcontext.RequestContext{}, 7)
			if got != nil || !errors.Is(err, tt.want) {
				t.Fatalf("permissions=%v, err=%v, want %v", got, err, tt.want)
			}
		})
	}
}

func TestRepository_ListPermissionsForRole_RejectsZeroRole(t *testing.T) {
	t.Parallel()

	// Zero means an unfiltered list in the old RPC. It must reach neither path.
	repo := New(&grpcdbshared.Client{})
	got, err := repo.ListPermissionsForRole(t.Context(), requestcontext.RequestContext{}, 0)
	if got != nil || !errors.Is(err, interfaces.ErrInvalidArgument) {
		t.Fatalf("permissions=%v, err=%v", got, err)
	}
}

func TestRepository_ListPermissionsForRole_LegacyPaginatesAndSkipsInactivePermissions(t *testing.T) {
	t.Parallel()

	var rolePermissionPages []uint32
	var permissionPages []uint32
	var permissionStatuses []iampb.EntityStatus

	repo := New(&grpcdbshared.Client{
		IAM: fakeIAMClient{
			listActiveRolePermissionKeysFn: func(_ context.Context, in *iampb.ListActiveRolePermissionKeysRequest, _ ...grpc.CallOption) (*iampb.ListActiveRolePermissionKeysResponse, error) {
				// During a rolling upgrade the next page can reach an older server.
				if in.GetAfterPermissionId() == 0 {
					return &iampb.ListActiveRolePermissionKeysResponse{PermissionKeys: []string{"partial"}, NextAfterPermissionId: 42}, nil
				}
				return nil, status.Error(codes.Unimplemented, "unknown RPC")
			},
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

func TestRepository_ListPermissionsForRole_LegacyShortCircuitsWhenRoleHasNoPermissions(t *testing.T) {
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
	listActiveRolePermissionKeysFn func(context.Context, *iampb.ListActiveRolePermissionKeysRequest, ...grpc.CallOption) (*iampb.ListActiveRolePermissionKeysResponse, error)
	listPermissionsFn              func(context.Context, *iampb.ListPermissionsRequest, ...grpc.CallOption) (*iampb.ListPermissionsResponse, error)
	listRolePermissionsFn          func(context.Context, *iampb.ListRolePermissionsRequest, ...grpc.CallOption) (*iampb.ListRolePermissionsResponse, error)
}

func (f fakeIAMClient) ListActiveRolePermissionKeys(ctx context.Context, in *iampb.ListActiveRolePermissionKeysRequest, opts ...grpc.CallOption) (*iampb.ListActiveRolePermissionKeysResponse, error) {
	if f.listActiveRolePermissionKeysFn == nil {
		return nil, status.Error(codes.Unimplemented, "unknown RPC")
	}
	return f.listActiveRolePermissionKeysFn(ctx, in, opts...)
}

func (f fakeIAMClient) ListPermissions(ctx context.Context, in *iampb.ListPermissionsRequest, opts ...grpc.CallOption) (*iampb.ListPermissionsResponse, error) {
	return f.listPermissionsFn(ctx, in, opts...)
}

func (f fakeIAMClient) ListRolePermissions(ctx context.Context, in *iampb.ListRolePermissionsRequest, opts ...grpc.CallOption) (*iampb.ListRolePermissionsResponse, error) {
	return f.listRolePermissionsFn(ctx, in, opts...)
}
