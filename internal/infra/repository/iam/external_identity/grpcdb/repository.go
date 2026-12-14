package grpcdb

import (
	"context"
	"fmt"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	externalidentity "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/external_identity"
	externalidentityrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/iam/external_identity"
	domainpagination "github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) ListExternalIdentities(ctx context.Context, rctx requestcontext.RequestContext, p domainpagination.Pagination, filter externalidentityrepo.ListFilter) ([]externalidentity.ExternalIdentity, domainpagination.Meta, error) {
	query := filter.Query
	if query == "" {
		query = p.Query
	}
	resp, err := r.client.IAM.ListExternalIdentities(ctx, &iampb.ListExternalIdentitiesRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Pagination: &iampb.PaginationRequest{
			Page:    p.Page,
			PerPage: p.PerPage,
			Sort:    p.Sort,
			Order:   p.Order,
			Query:   query,
		},
		IdentityProviderId:      filter.IdentityProviderID,
		DelegatedAssignableOnly: filter.DelegatedAssignableOnly,
	})
	if err != nil {
		return nil, domainpagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}
	items := make([]externalidentity.ExternalIdentity, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		if item == nil {
			continue
		}
		items = append(items, toDomainExternalIdentity(item))
	}
	meta := domainpagination.Meta{
		Page:        resp.GetMeta().GetPage(),
		PerPage:     resp.GetMeta().GetPerPage(),
		Total:       resp.GetMeta().GetTotal(),
		UniqueUsers: resp.GetUniqueUsers(),
	}
	return items, meta, nil
}

func (r *Repository) GetExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID uint64) (externalidentity.ExternalIdentity, error) {
	resp, err := r.client.IAM.GetExternalIdentity(ctx, &iampb.GetExternalIdentityRequest{
		Context:            grpcdbshared.ToCommonRequestContext(rctx),
		ExternalIdentityId: externalIdentityID,
	})
	if err != nil {
		return externalidentity.ExternalIdentity{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetExternalIdentity() == nil {
		return externalidentity.ExternalIdentity{}, fmt.Errorf("missing external identity in response")
	}
	return toDomainExternalIdentity(resp.GetExternalIdentity()), nil
}

func (r *Repository) GetExternalIdentityByProviderSubject(ctx context.Context, rctx requestcontext.RequestContext, identityProviderID uint64, subject string) (externalidentity.ExternalIdentity, error) {
	resp, err := r.client.IAM.GetExternalIdentityByProviderSubject(ctx, &iampb.GetExternalIdentityByProviderSubjectRequest{
		Context:            grpcdbshared.ToCommonRequestContext(rctx),
		IdentityProviderId: identityProviderID,
		ExternalSubject:    subject,
	})
	if err != nil {
		return externalidentity.ExternalIdentity{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetExternalIdentity() == nil {
		return externalidentity.ExternalIdentity{}, fmt.Errorf("missing external identity in response")
	}
	return toDomainExternalIdentity(resp.GetExternalIdentity()), nil
}

func (r *Repository) GetExternalIdentityByProviderUser(ctx context.Context, rctx requestcontext.RequestContext, identityProviderID, userID uint64) (externalidentity.ExternalIdentity, error) {
	resp, err := r.client.IAM.GetExternalIdentityByProviderUser(ctx, &iampb.GetExternalIdentityByProviderUserRequest{
		Context:            grpcdbshared.ToCommonRequestContext(rctx),
		IdentityProviderId: identityProviderID,
		UserId:             userID,
	})
	if err != nil {
		return externalidentity.ExternalIdentity{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetExternalIdentity() == nil {
		return externalidentity.ExternalIdentity{}, fmt.Errorf("missing external identity in response")
	}
	return toDomainExternalIdentity(resp.GetExternalIdentity()), nil
}

func (r *Repository) RebindExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID, userID, expectedUserID uint64) (externalidentity.ExternalIdentity, error) {
	resp, err := r.client.IAM.RebindExternalIdentity(ctx, &iampb.RebindExternalIdentityRequest{
		Context:            grpcdbshared.ToCommonRequestContext(rctx),
		ExternalIdentityId: externalIdentityID,
		UserId:             userID,
		ExpectedUserId:     expectedUserID,
	})
	if err != nil {
		return externalidentity.ExternalIdentity{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetExternalIdentity() == nil {
		return externalidentity.ExternalIdentity{}, fmt.Errorf("missing external identity in response")
	}
	return toDomainExternalIdentity(resp.GetExternalIdentity()), nil
}

func (r *Repository) DeleteExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, externalIdentityID, expectedUserID uint64) error {
	_, err := r.client.IAM.DeleteExternalIdentity(ctx, &iampb.DeleteExternalIdentityRequest{
		Context:            grpcdbshared.ToCommonRequestContext(rctx),
		ExternalIdentityId: externalIdentityID,
		ExpectedUserId:     expectedUserID,
	})
	if err != nil {
		return grpcdbshared.MapGRPCError(err)
	}
	return nil
}

func (r *Repository) UpsertExternalIdentity(ctx context.Context, rctx requestcontext.RequestContext, in externalidentityrepo.UpsertInput) (externalidentity.ExternalIdentity, error) {
	resp, err := r.client.IAM.UpsertExternalIdentity(ctx, &iampb.UpsertExternalIdentityRequest{
		CreateOnly:                 in.CreateOnly,
		ExpectedExternalIdentityId: in.ExpectedExternalIdentityID,
		ExpectedIssuer:             in.ExpectedIssuer,
		Context:                    grpcdbshared.ToCommonRequestContext(rctx),
		IdentityProviderId:         in.IdentityProviderID,
		UserId:                     in.UserID,
		ExternalSubject:            in.ExternalSubject,
		ExternalEmail:              in.ExternalEmail,
		ExternalName:               in.ExternalName,
		LastLoginAt:                timeToTimestamp(in.LastLoginAt),
	})
	if err != nil {
		return externalidentity.ExternalIdentity{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetExternalIdentity() == nil {
		return externalidentity.ExternalIdentity{}, fmt.Errorf("missing external identity in response")
	}
	return toDomainExternalIdentity(resp.GetExternalIdentity()), nil
}

func timeToTimestamp(value time.Time) *timestamppb.Timestamp {
	if value.IsZero() {
		return nil
	}
	return timestamppb.New(value.UTC())
}

func toDomainExternalIdentity(item *iampb.ExternalIdentity) externalidentity.ExternalIdentity {
	if item == nil {
		return externalidentity.ExternalIdentity{}
	}
	return externalidentity.ExternalIdentity{
		ID:                 item.GetId(),
		IdentityProviderID: item.GetIdentityProviderId(),
		UserID:             item.GetUserId(),
		ExternalSubject:    item.GetExternalSubject(),
		ExternalEmail:      item.GetExternalEmail(),
		ExternalName:       item.GetExternalName(),
		ProviderKey:        item.GetProviderKey(),
		ProviderName:       item.GetProviderName(),
		UserEmail:          item.GetUserEmail(),
		UserFullName:       item.GetUserFullName(),
		UserStatus:         grpcdbshared.ToPortsEntityStatus(item.GetUserStatus()),
		LastLoginAt:        grpcdbshared.TsToTime(item.GetLastLoginAt()),
		CreatedAt:          grpcdbshared.TsToTime(item.GetCreatedAt()),
		UpdatedAt:          grpcdbshared.TsToTime(item.GetUpdatedAt()),
	}
}
