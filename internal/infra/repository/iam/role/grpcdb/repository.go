package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	domainpagination "github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) ListRoles(ctx context.Context, rctx requestcontext.RequestContext, p domainpagination.Pagination, st status.EntityStatus, delegatedAssignableOnly bool) ([]role.Role, domainpagination.Meta, error) {
	resp, err := r.client.IAM.ListRoles(ctx, &iampb.ListRolesRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Pagination: &iampb.PaginationRequest{
			Page:    p.Page,
			PerPage: p.PerPage,
			Sort:    p.Sort,
			Order:   p.Order,
			Query:   p.Query,
		},
		Status:                  grpcdbshared.ToIamEntityStatus(st),
		DelegatedAssignableOnly: delegatedAssignableOnly,
	})
	if err != nil {
		return nil, domainpagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}
	out := make([]role.Role, 0, len(resp.GetItems()))
	for _, it := range resp.GetItems() {
		if it == nil {
			continue
		}
		out = append(out, toDomainRole(it))
	}
	meta := domainpagination.Meta{}
	if resp.GetMeta() != nil {
		meta = domainpagination.Meta{Page: resp.Meta.Page, PerPage: resp.Meta.PerPage, Total: resp.Meta.Total}
	}
	return out, meta, nil
}

func (r *Repository) GetRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (role.Role, error) {
	resp, err := r.client.IAM.GetRole(ctx, &iampb.GetRoleRequest{Context: grpcdbshared.ToCommonRequestContext(rctx), RoleId: roleID})
	if err != nil {
		return role.Role{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetRole() == nil {
		return role.Role{}, fmt.Errorf("missing role in response")
	}
	return toDomainRole(resp.Role), nil
}

func (r *Repository) CreateRole(ctx context.Context, rctx requestcontext.RequestContext, in role.Role) (role.Role, error) {
	resp, err := r.client.IAM.CreateRole(ctx, &iampb.CreateRoleRequest{
		Context:             grpcdbshared.ToCommonRequestContext(rctx),
		Name:                in.Name,
		Description:         in.Description,
		Status:              grpcdbshared.ToIamEntityStatus(in.Status),
		DelegatedAssignable: in.DelegatedAssignable,
	})
	if err != nil {
		return role.Role{}, grpcdbshared.MapGRPCError(err)
	}
	roleResp := resp.GetRole()
	if roleResp == nil {
		return role.Role{}, fmt.Errorf("missing role in response")
	}
	return r.GetRole(ctx, rctx, roleResp.Id)
}

func (r *Repository) UpdateRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64, patch role.RolePatch) (role.Role, error) {
	req := &iampb.UpdateRoleRequest{Context: grpcdbshared.ToCommonRequestContext(rctx), RoleId: roleID}
	req.Name = patch.Name
	req.Description = patch.Description
	if patch.Status != nil {
		st := grpcdbshared.ToIamEntityStatus(*patch.Status)
		req.Status = &st
	}
	req.DelegatedAssignable = patch.DelegatedAssignable

	resp, err := r.client.IAM.UpdateRole(ctx, req)
	if err != nil {
		return role.Role{}, grpcdbshared.MapGRPCError(err)
	}
	roleResp := resp.GetRole()
	if roleResp == nil {
		return role.Role{}, fmt.Errorf("missing role in response")
	}
	return r.GetRole(ctx, rctx, roleResp.Id)
}

func (r *Repository) DeleteRole(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) (bool, error) {
	resp, err := r.client.IAM.DeleteRole(ctx, &iampb.DeleteRoleRequest{Context: grpcdbshared.ToCommonRequestContext(rctx), RoleId: roleID})
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetDeleted(), nil
}

func toDomainRole(rp *iampb.Role) role.Role {
	if rp == nil {
		return role.Role{}
	}
	return role.Role{
		ID:                  rp.Id,
		Name:                rp.Name,
		Description:         rp.Description,
		Status:              grpcdbshared.ToPortsEntityStatus(rp.Status),
		DelegatedAssignable: rp.DelegatedAssignable,
		CreatedAt:           grpcdbshared.TsToTime(rp.CreatedAt),
	}
}
