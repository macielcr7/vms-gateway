package grpcdb

import (
	"context"
	"fmt"

	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role_permission"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	domainpagination "github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
)

const listPermissionsForRolePerPage uint32 = 1000

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) ListRolePermissions(ctx context.Context, rctx requestcontext.RequestContext, p domainpagination.Pagination, roleID uint64, permissionID uint64) ([]rolepermission.RolePermission, domainpagination.Meta, error) {
	resp, err := r.client.IAM.ListRolePermissions(ctx, &iampb.ListRolePermissionsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Pagination: &iampb.PaginationRequest{
			Page:    p.Page,
			PerPage: p.PerPage,
			Sort:    p.Sort,
			Order:   p.Order,
			Query:   p.Query,
		},
		RoleId:       roleID,
		PermissionId: permissionID,
	})
	if err != nil {
		return nil, domainpagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}
	out := make([]rolepermission.RolePermission, 0, len(resp.GetItems()))
	for _, it := range resp.GetItems() {
		if it == nil {
			continue
		}
		out = append(out, toDomainRolePermission(it))
	}
	meta := domainpagination.Meta{}
	if resp.GetMeta() != nil {
		meta = domainpagination.Meta{Page: resp.Meta.Page, PerPage: resp.Meta.PerPage, Total: resp.Meta.Total}
	}
	return out, meta, nil
}

func (r *Repository) GetRolePermission(ctx context.Context, rctx requestcontext.RequestContext, rolePermissionID uint64) (rolepermission.RolePermission, error) {
	resp, err := r.client.IAM.GetRolePermission(ctx, &iampb.GetRolePermissionRequest{Context: grpcdbshared.ToCommonRequestContext(rctx), RolePermissionId: rolePermissionID})
	if err != nil {
		return rolepermission.RolePermission{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetRolePermission() == nil {
		return rolepermission.RolePermission{}, fmt.Errorf("missing role_permission in response")
	}
	return toDomainRolePermission(resp.RolePermission), nil
}

func (r *Repository) CreateRolePermission(ctx context.Context, rctx requestcontext.RequestContext, roleID, permissionID, grantedBy uint64) (rolepermission.RolePermission, error) {
	resp, err := r.client.IAM.CreateRolePermission(ctx, &iampb.CreateRolePermissionRequest{
		Context:      grpcdbshared.ToCommonRequestContext(rctx),
		RoleId:       roleID,
		PermissionId: permissionID,
		GrantedBy:    grantedBy,
	})
	if err != nil {
		return rolepermission.RolePermission{}, grpcdbshared.MapGRPCError(err)
	}
	rp := resp.GetRolePermission()
	if rp == nil {
		return rolepermission.RolePermission{}, fmt.Errorf("missing role_permission in response")
	}
	return r.GetRolePermission(ctx, rctx, rp.Id)
}

func (r *Repository) UpdateRolePermission(ctx context.Context, rctx requestcontext.RequestContext, rolePermissionID uint64, patch rolepermission.RolePermissionPatch) (rolepermission.RolePermission, error) {
	req := &iampb.UpdateRolePermissionRequest{Context: grpcdbshared.ToCommonRequestContext(rctx), RolePermissionId: rolePermissionID}
	req.RoleId = patch.RoleID
	req.PermissionId = patch.PermissionID
	req.GrantedBy = patch.GrantedBy

	resp, err := r.client.IAM.UpdateRolePermission(ctx, req)
	if err != nil {
		return rolepermission.RolePermission{}, grpcdbshared.MapGRPCError(err)
	}
	rp := resp.GetRolePermission()
	if rp == nil {
		return rolepermission.RolePermission{}, fmt.Errorf("missing role_permission in response")
	}
	return r.GetRolePermission(ctx, rctx, rp.Id)
}

func (r *Repository) DeleteRolePermission(ctx context.Context, rctx requestcontext.RequestContext, rolePermissionID uint64) (bool, error) {
	resp, err := r.client.IAM.DeleteRolePermission(ctx, &iampb.DeleteRolePermissionRequest{Context: grpcdbshared.ToCommonRequestContext(rctx), RolePermissionId: rolePermissionID})
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetDeleted(), nil
}

// ListPermissionsForRole loads the active permission keys granted to one role.
func (r *Repository) ListPermissionsForRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (map[string]struct{}, error) {
	if roleID == 0 {
		return nil, interfaces.ErrInvalidArgument
	}

	var out map[string]struct{}
	var afterPermissionID uint64
	requestContext := grpcdbshared.ToCommonRequestContext(rctx)
	for {
		resp, err := r.client.IAM.ListActiveRolePermissionKeys(ctx, &iampb.ListActiveRolePermissionKeysRequest{
			Context:           requestContext,
			RoleId:            roleID,
			AfterPermissionId: afterPermissionID,
		})
		if err != nil {
			if grpcstatus.Code(err) == codes.Unimplemented {
				return r.listPermissionsForRoleLegacy(ctx, rctx, roleID)
			}
			return nil, grpcdbshared.MapGRPCError(err)
		}

		keys := resp.GetPermissionKeys()
		if out == nil {
			out = make(map[string]struct{}, len(keys))
		}
		for _, key := range keys {
			out[key] = struct{}{}
		}
		next := resp.GetNextAfterPermissionId()
		if next == 0 {
			return out, nil
		}
		if next <= afterPermissionID {
			return nil, fmt.Errorf("permission key cursor did not advance for role %d", roleID)
		}
		afterPermissionID = next
	}
}

func (r *Repository) listPermissionsForRoleLegacy(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (map[string]struct{}, error) {
	permIDs := map[uint64]struct{}{}
	out := map[string]struct{}{}
	rolePermissionsPage := uint32(1)
	rolePermissionsFetched := uint64(0)

	for {
		rpResp, err := r.client.IAM.ListRolePermissions(ctx, &iampb.ListRolePermissionsRequest{
			Context: grpcdbshared.ToCommonRequestContext(rctx),
			Pagination: &iampb.PaginationRequest{
				Page:    rolePermissionsPage,
				PerPage: listPermissionsForRolePerPage,
			},
			RoleId: roleID,
		})
		if err != nil {
			return nil, grpcdbshared.MapGRPCError(err)
		}

		items := rpResp.GetItems()
		for _, rp := range items {
			if rp == nil {
				continue
			}
			permIDs[rp.PermissionId] = struct{}{}
		}
		rolePermissionsFetched += uint64(len(items))

		if !hasMorePages(len(items), rpResp.GetMeta(), listPermissionsForRolePerPage, rolePermissionsFetched) {
			break
		}
		rolePermissionsPage++
	}

	if len(permIDs) == 0 {
		return out, nil
	}

	remaining := make(map[uint64]struct{}, len(permIDs))
	for permissionID := range permIDs {
		remaining[permissionID] = struct{}{}
	}

	permissionsPage := uint32(1)
	permissionsFetched := uint64(0)

	for len(remaining) > 0 {
		pResp, err := r.client.IAM.ListPermissions(ctx, &iampb.ListPermissionsRequest{
			Context: grpcdbshared.ToCommonRequestContext(rctx),
			Pagination: &iampb.PaginationRequest{
				Page:    permissionsPage,
				PerPage: listPermissionsForRolePerPage,
			},
			Status: grpcdbshared.ToIamEntityStatus(status.EntityStatusActive),
		})
		if err != nil {
			return nil, grpcdbshared.MapGRPCError(err)
		}

		items := pResp.GetItems()
		for _, p := range items {
			if p == nil || p.GetStatus() != iampb.EntityStatus_ENTITY_STATUS_ACTIVE {
				continue
			}
			if _, ok := remaining[p.Id]; !ok {
				continue
			}
			out[p.Permission] = struct{}{}
			delete(remaining, p.Id)
		}
		permissionsFetched += uint64(len(items))

		if !hasMorePages(len(items), pResp.GetMeta(), listPermissionsForRolePerPage, permissionsFetched) {
			break
		}
		permissionsPage++
	}

	return out, nil
}

func hasMorePages(itemsLen int, meta *iampb.PaginationMeta, defaultPerPage uint32, fetched uint64) bool {
	if itemsLen == 0 {
		return false
	}

	perPage := defaultPerPage
	if meta != nil && meta.GetPerPage() > 0 {
		perPage = meta.GetPerPage()
	}

	if meta != nil && meta.GetTotal() > 0 {
		return fetched < meta.GetTotal()
	}

	return itemsLen >= int(perPage)
}

func toDomainRolePermission(rp *iampb.RolePermission) rolepermission.RolePermission {
	if rp == nil {
		return rolepermission.RolePermission{}
	}
	return rolepermission.RolePermission{
		ID:           rp.Id,
		RoleID:       rp.RoleId,
		PermissionID: rp.PermissionId,
		GrantedBy:    rp.GrantedBy,
		CreatedAt:    grpcdbshared.TsToTime(rp.CreatedAt),
	}
}
