package grpcdb

import (
	"context"
	"fmt"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	serviceaccount "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/service_account"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	idempotency "github.com/macielcr7/vms-gateway/internal/domain/repository/idempotency/key"
	domainpagination "github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) ListServiceAccounts(ctx context.Context, rctx requestcontext.RequestContext, p domainpagination.Pagination, roleID uint64, st status.EntityStatus, delegatedAssignableOnly bool) ([]serviceaccount.ServiceAccount, domainpagination.Meta, error) {
	resp, err := r.client.IAM.ListServiceAccounts(ctx, &iampb.ListServiceAccountsRequest{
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
	items := make([]serviceaccount.ServiceAccount, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		if item == nil {
			continue
		}
		items = append(items, toDomainServiceAccount(item))
	}
	meta := domainpagination.Meta{}
	if resp.GetMeta() != nil {
		meta = domainpagination.Meta{Page: resp.Meta.Page, PerPage: resp.Meta.PerPage, Total: resp.Meta.Total}
	}
	return items, meta, nil
}

func (r *Repository) GetServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64) (serviceaccount.ServiceAccount, error) {
	resp, err := r.client.IAM.GetServiceAccount(ctx, &iampb.GetServiceAccountRequest{
		Context:          grpcdbshared.ToCommonRequestContext(rctx),
		ServiceAccountId: serviceAccountID,
	})
	if err != nil {
		return serviceaccount.ServiceAccount{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetServiceAccount() == nil {
		return serviceaccount.ServiceAccount{}, fmt.Errorf("missing service_account in response")
	}
	return toDomainServiceAccount(resp.GetServiceAccount()), nil
}

func (r *Repository) CreateServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, in serviceaccount.ServiceAccount, clientSecret string) (serviceaccount.ServiceAccount, error) {
	req := &iampb.CreateServiceAccountRequest{
		Context:      grpcdbshared.ToCommonRequestContext(rctx),
		ClientId:     in.ClientID,
		ClientSecret: clientSecret,
		Name:         in.Name,
		Description:  in.Description,
		RoleId:       in.RoleID,
		Status:       grpcdbshared.ToIamEntityStatus(in.Status),
	}
	if execution, ok := idempotency.ExecutionFromContext(ctx); ok {
		return r.issueSecret(ctx, execution, &iampb.IssueServiceAccountSecretRequest{
			Mutation: &iampb.IssueServiceAccountSecretRequest_Create{Create: req},
		})
	}
	resp, err := r.client.IAM.CreateServiceAccount(ctx, req)
	if err != nil {
		return serviceaccount.ServiceAccount{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetServiceAccount() == nil {
		return serviceaccount.ServiceAccount{}, fmt.Errorf("missing service_account in response")
	}
	return toDomainServiceAccount(resp.GetServiceAccount()), nil
}

func (r *Repository) UpdateServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64, patch serviceaccount.Patch) (serviceaccount.ServiceAccount, error) {
	req := &iampb.UpdateServiceAccountRequest{
		Context:          grpcdbshared.ToCommonRequestContext(rctx),
		ServiceAccountId: serviceAccountID,
	}
	req.Name = patch.Name
	req.Description = patch.Description
	req.RoleId = patch.RoleID
	if patch.Status != nil {
		statusValue := grpcdbshared.ToIamEntityStatus(*patch.Status)
		req.Status = &statusValue
	}
	resp, err := r.client.IAM.UpdateServiceAccount(ctx, req)
	if err != nil {
		return serviceaccount.ServiceAccount{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetServiceAccount() == nil {
		return serviceaccount.ServiceAccount{}, fmt.Errorf("missing service_account in response")
	}
	return toDomainServiceAccount(resp.GetServiceAccount()), nil
}

func (r *Repository) DeleteServiceAccount(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64) (bool, error) {
	resp, err := r.client.IAM.DeleteServiceAccount(ctx, &iampb.DeleteServiceAccountRequest{
		Context:          grpcdbshared.ToCommonRequestContext(rctx),
		ServiceAccountId: serviceAccountID,
	})
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetDeleted(), nil
}

func (r *Repository) RotateServiceAccountSecret(ctx context.Context, rctx requestcontext.RequestContext, serviceAccountID uint64, clientSecret string) (serviceaccount.ServiceAccount, error) {
	req := &iampb.RotateServiceAccountSecretRequest{
		Context:          grpcdbshared.ToCommonRequestContext(rctx),
		ServiceAccountId: serviceAccountID,
		ClientSecret:     clientSecret,
	}
	if execution, ok := idempotency.ExecutionFromContext(ctx); ok {
		return r.issueSecret(ctx, execution, &iampb.IssueServiceAccountSecretRequest{
			Mutation: &iampb.IssueServiceAccountSecretRequest_Rotate{Rotate: req},
		})
	}
	resp, err := r.client.IAM.RotateServiceAccountSecret(ctx, req)
	if err != nil {
		return serviceaccount.ServiceAccount{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetServiceAccount() == nil {
		return serviceaccount.ServiceAccount{}, fmt.Errorf("missing service_account in response")
	}
	return toDomainServiceAccount(resp.GetServiceAccount()), nil
}

func (r *Repository) issueSecret(ctx context.Context, execution idempotency.Execution, req *iampb.IssueServiceAccountSecretRequest) (serviceaccount.ServiceAccount, error) {
	req.Scope, req.IdempotencyKey, req.OwnerToken = execution.Scope, execution.Key, execution.OwnerToken
	resp, err := r.client.IAM.IssueServiceAccountSecret(ctx, req)
	if grpcstatus.Code(err) == codes.Unimplemented {
		return serviceaccount.ServiceAccount{}, interfaces.ErrUnavailable
	}
	if err != nil {
		return serviceaccount.ServiceAccount{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetServiceAccount() == nil {
		return serviceaccount.ServiceAccount{}, fmt.Errorf("missing service_account in response")
	}
	return toDomainServiceAccount(resp.GetServiceAccount()), nil
}

func toDomainServiceAccount(in *iampb.ServiceAccount) serviceaccount.ServiceAccount {
	if in == nil {
		return serviceaccount.ServiceAccount{}
	}
	return serviceaccount.ServiceAccount{
		ID:              in.Id,
		ClientID:        in.ClientId,
		Name:            in.Name,
		Description:     in.Description,
		RoleID:          in.RoleId,
		Status:          grpcdbshared.ToPortsEntityStatus(in.Status),
		LastUsedAt:      grpcdbshared.TsToTime(in.LastUsedAt),
		CreatedAt:       grpcdbshared.TsToTime(in.CreatedAt),
		UpdatedAt:       grpcdbshared.TsToTime(in.UpdatedAt),
		HasClientSecret: in.HasClientSecret,
	}
}
