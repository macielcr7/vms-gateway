package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/permission"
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

func (r *Repository) ListPermissions(ctx context.Context, rctx requestcontext.RequestContext, p domainpagination.Pagination, st status.EntityStatus) ([]permission.Permission, domainpagination.Meta, error) {
	resp, err := r.client.IAM.ListPermissions(ctx, &iampb.ListPermissionsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Pagination: &iampb.PaginationRequest{
			Page:    p.Page,
			PerPage: p.PerPage,
			Sort:    p.Sort,
			Order:   p.Order,
			Query:   p.Query,
		},
		Status: grpcdbshared.ToIamEntityStatus(st),
	})
	if err != nil {
		return nil, domainpagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}
	out := make([]permission.Permission, 0, len(resp.GetItems()))
	for _, it := range resp.GetItems() {
		if it == nil {
			continue
		}
		out = append(out, toDomainPermission(it))
	}
	meta := domainpagination.Meta{}
	if resp.GetMeta() != nil {
		meta = domainpagination.Meta{Page: resp.Meta.Page, PerPage: resp.Meta.PerPage, Total: resp.Meta.Total}
	}
	return out, meta, nil
}

func (r *Repository) GetPermission(ctx context.Context, rctx requestcontext.RequestContext, permissionID uint64) (permission.Permission, error) {
	resp, err := r.client.IAM.GetPermission(ctx, &iampb.GetPermissionRequest{Context: grpcdbshared.ToCommonRequestContext(rctx), PermissionId: permissionID})
	if err != nil {
		return permission.Permission{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetPermission() == nil {
		return permission.Permission{}, fmt.Errorf("missing permission in response")
	}
	return toDomainPermission(resp.Permission), nil
}

func (r *Repository) CreatePermission(ctx context.Context, rctx requestcontext.RequestContext, in permission.Permission) (permission.Permission, error) {
	resp, err := r.client.IAM.CreatePermission(ctx, &iampb.CreatePermissionRequest{
		Context:     grpcdbshared.ToCommonRequestContext(rctx),
		Permission:  in.Permission,
		Description: in.Description,
		Status:      grpcdbshared.ToIamEntityStatus(in.Status),
	})
	if err != nil {
		return permission.Permission{}, grpcdbshared.MapGRPCError(err)
	}
	p := resp.GetPermission()
	if p == nil {
		return permission.Permission{}, fmt.Errorf("missing permission in response")
	}
	return r.GetPermission(ctx, rctx, p.Id)
}

func (r *Repository) UpdatePermission(ctx context.Context, rctx requestcontext.RequestContext, permissionID uint64, patch permission.PermissionPatch) (permission.Permission, error) {
	req := &iampb.UpdatePermissionRequest{Context: grpcdbshared.ToCommonRequestContext(rctx), PermissionId: permissionID}
	req.Permission = patch.Permission
	req.Description = patch.Description
	if patch.Status != nil {
		st := grpcdbshared.ToIamEntityStatus(*patch.Status)
		req.Status = &st
	}

	resp, err := r.client.IAM.UpdatePermission(ctx, req)
	if err != nil {
		return permission.Permission{}, grpcdbshared.MapGRPCError(err)
	}
	p := resp.GetPermission()
	if p == nil {
		return permission.Permission{}, fmt.Errorf("missing permission in response")
	}
	return r.GetPermission(ctx, rctx, p.Id)
}

func (r *Repository) DeletePermission(ctx context.Context, rctx requestcontext.RequestContext, permissionID uint64) (bool, error) {
	resp, err := r.client.IAM.DeletePermission(ctx, &iampb.DeletePermissionRequest{Context: grpcdbshared.ToCommonRequestContext(rctx), PermissionId: permissionID})
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetDeleted(), nil
}

func toDomainPermission(p *iampb.Permission) permission.Permission {
	if p == nil {
		return permission.Permission{}
	}
	return permission.Permission{
		ID:          p.Id,
		Permission:  p.Permission,
		Description: p.Description,
		Status:      grpcdbshared.ToPortsEntityStatus(p.Status),
		CreatedAt:   grpcdbshared.TsToTime(p.CreatedAt),
	}
}
