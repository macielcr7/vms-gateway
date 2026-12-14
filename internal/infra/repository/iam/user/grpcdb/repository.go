package grpcdb

import (
	"context"
	"fmt"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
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

func (r *Repository) ListUsers(ctx context.Context, rctx requestcontext.RequestContext, p domainpagination.Pagination, roleID uint64, st status.EntityStatus, delegatedAssignableOnly bool) ([]user.User, domainpagination.Meta, error) {
	resp, err := r.client.IAM.ListUsers(ctx, &iampb.ListUsersRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Pagination: &iampb.PaginationRequest{
			Page:    p.Page,
			PerPage: p.PerPage,
			Sort:    p.Sort,
			Order:   p.Order,
			Query:   p.Query,
		},
		RoleId:                  roleID,
		Status:                  grpcdbshared.ToIamEntityStatus(st),
		DelegatedAssignableOnly: delegatedAssignableOnly,
	})
	if err != nil {
		return nil, domainpagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}
	out := make([]user.User, 0, len(resp.GetItems()))
	for _, it := range resp.GetItems() {
		if it == nil {
			continue
		}
		out = append(out, toDomainUser(it))
	}
	meta := domainpagination.Meta{}
	if resp.GetMeta() != nil {
		meta = domainpagination.Meta{Page: resp.Meta.Page, PerPage: resp.Meta.PerPage, Total: resp.Meta.Total}
	}
	return out, meta, nil
}

func (r *Repository) GetUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (user.User, error) {
	resp, err := r.client.IAM.GetUser(ctx, &iampb.GetUserRequest{Context: grpcdbshared.ToCommonRequestContext(rctx), UserId: userID})
	if err != nil {
		return user.User{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetUser() == nil {
		return user.User{}, fmt.Errorf("missing user in response")
	}
	return toDomainUser(resp.User), nil
}

func (r *Repository) CreateUser(ctx context.Context, rctx requestcontext.RequestContext, in user.User, password string) (user.User, error) {
	resp, err := r.client.IAM.CreateUser(ctx, &iampb.CreateUserRequest{
		Context:             grpcdbshared.ToCommonRequestContext(rctx),
		Username:            in.Username,
		Email:               in.Email,
		Password:            password,
		FullName:            in.FullName,
		RoleId:              in.RoleID,
		CondominiumId:       in.CondominiumID,
		Department:          in.Department,
		Phone:               in.Phone,
		AvatarUrl:           in.AvatarURL,
		Status:              grpcdbshared.ToIamEntityStatus(in.Status),
		ForcePasswordChange: in.ForcePasswordChange,
	})
	if err != nil {
		return user.User{}, grpcdbshared.MapGRPCError(err)
	}
	u := resp.GetUser()
	if u == nil {
		return user.User{}, fmt.Errorf("missing user in response")
	}
	return r.GetUser(ctx, rctx, u.Id)
}

func (r *Repository) UpdateUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64, patch user.UserPatch) (user.User, error) {
	req := &iampb.UpdateUserRequest{Context: grpcdbshared.ToCommonRequestContext(rctx), UserId: userID}
	req.Username = patch.Username
	req.Email = patch.Email
	req.Password = patch.Password
	req.PasswordSessionId = patch.PasswordSessionID
	req.FullName = patch.FullName
	req.RoleId = patch.RoleID
	req.CondominiumId = patch.CondominiumID
	req.Department = patch.Department
	req.Phone = patch.Phone
	req.AvatarUrl = patch.AvatarURL
	if patch.Status != nil {
		st := grpcdbshared.ToIamEntityStatus(*patch.Status)
		req.Status = &st
	}
	req.ForcePasswordChange = patch.ForcePasswordChange

	resp, err := r.client.IAM.UpdateUser(ctx, req)
	if err != nil {
		return user.User{}, grpcdbshared.MapGRPCError(err)
	}
	u := resp.GetUser()
	if u == nil {
		return user.User{}, fmt.Errorf("missing user in response")
	}
	return toDomainUser(u), nil
}

func (r *Repository) DeleteUser(ctx context.Context, rctx requestcontext.RequestContext, userID uint64) (bool, error) {
	resp, err := r.client.IAM.DeleteUser(ctx, &iampb.DeleteUserRequest{Context: grpcdbshared.ToCommonRequestContext(rctx), UserId: userID})
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetDeleted(), nil
}

func toDomainUser(u *iampb.User) user.User {
	if u == nil {
		return user.User{}
	}
	return user.User{
		ID:                  u.Id,
		Username:            u.Username,
		Email:               u.Email,
		FullName:            u.FullName,
		RoleID:              u.RoleId,
		CondominiumID:       u.CondominiumId,
		Department:          u.Department,
		Phone:               u.Phone,
		AvatarURL:           u.AvatarUrl,
		Status:              grpcdbshared.ToPortsEntityStatus(u.Status),
		LastLogin:           grpcdbshared.TsToTime(u.LastLogin),
		PasswordChangedAt:   grpcdbshared.TsToTime(u.PasswordChangedAt),
		ForcePasswordChange: u.ForcePasswordChange,
		AuthGeneration:      u.GetAuthGeneration(),
		CreatedAt:           grpcdbshared.TsToTime(u.CreatedAt),
		UpdatedAt:           grpcdbshared.TsToTime(u.UpdatedAt),
	}
}
