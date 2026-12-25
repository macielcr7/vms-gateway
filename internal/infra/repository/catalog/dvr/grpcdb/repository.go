package grpcdb

import (
	"context"
	"fmt"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	domainpagination "github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Repository struct {
	client *grpcdbshared.Client
}

func New(client *grpcdbshared.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) ListDvrs(ctx context.Context, rctx requestcontext.RequestContext, p domainpagination.Pagination, status dvr.DvrStatus, manufacturer string) ([]dvr.Dvr, domainpagination.Meta, error) {
	manufacturer = dvr.NormalizeManufacturer(manufacturer)

	resp, err := r.client.Catalog.ListDvrs(ctx, &catalogpb.ListDvrsRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		Pagination: &catalogpb.PaginationRequest{
			Page:    p.Page,
			PerPage: p.PerPage,
			Sort:    p.Sort,
			Order:   p.Order,
			Query:   p.Query,
		},
		Status:             grpcdbshared.ToCommonDvrStatus(status),
		Manufacturer:       manufacturer,
		IncludeCredentials: false,
	})
	if err != nil {
		return nil, domainpagination.Meta{}, grpcdbshared.MapGRPCError(err)
	}

	out := make([]dvr.Dvr, 0, len(resp.GetItems()))
	for _, it := range resp.GetItems() {
		if it == nil {
			continue
		}
		out = append(out, dvr.Dvr{
			ID:              it.Id,
			Name:            it.Name,
			Description:     it.Description,
			CondominiumID:   it.CondominiumId,
			CondominiumName: it.GetCondominiumName(),
			IPAddress:       it.IpAddress,
			Port:            it.Port,
			Username:        it.Username,
			Manufacturer:    dvr.NormalizeManufacturer(it.Manufacturer),
			Model:           it.Model,
			FirmwareVersion: it.FirmwareVersion,
			SerialNumber:    it.SerialNumber,
			Status:          grpcdbshared.ToPortsDvrStatus(it.Status),
			MaxChannels:     it.MaxChannels,
			CreatedAt:       grpcdbshared.TsToTime(it.CreatedAt),
			UpdatedAt:       grpcdbshared.TsToTime(it.UpdatedAt),
		})
	}

	meta := domainpagination.Meta{}
	if resp.GetMeta() != nil {
		meta = domainpagination.Meta{Page: resp.Meta.Page, PerPage: resp.Meta.PerPage, Total: resp.Meta.Total}
	}
	return out, meta, nil
}

func (r *Repository) CountDvrs(ctx context.Context, rctx requestcontext.RequestContext, status, manufacturer, query string) (uint64, error) {
	manufacturer = dvr.NormalizeManufacturer(manufacturer)

	resp, err := r.client.Catalog.CountDvrs(ctx, &catalogpb.CountDvrsRequest{
		Context:      grpcdbshared.ToCommonRequestContext(rctx),
		Status:       grpcdbshared.ToCommonDvrStatus(dvr.DvrStatus(status)),
		Manufacturer: manufacturer,
		Query:        query,
	})
	if err != nil {
		return 0, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetTotal(), nil
}

func (r *Repository) GetDvr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) (dvr.Dvr, error) {
	return r.getDvr(ctx, rctx, dvrID, false)
}

func (r *Repository) CreateDvr(ctx context.Context, rctx requestcontext.RequestContext, in dvr.Dvr, password string) (dvr.Dvr, error) {
	resp, err := r.client.Catalog.CreateDvr(ctx, &catalogpb.CreateDvrRequest{
		Context:         grpcdbshared.ToCommonRequestContext(rctx),
		Name:            in.Name,
		Description:     in.Description,
		CondominiumId:   in.CondominiumID,
		IpAddress:       in.IPAddress,
		Port:            in.Port,
		Username:        in.Username,
		Password:        password,
		Manufacturer:    in.Manufacturer,
		Model:           in.Model,
		FirmwareVersion: in.FirmwareVersion,
		SerialNumber:    in.SerialNumber,
		Status:          grpcdbshared.ToCommonDvrStatus(in.Status),
		MaxChannels:     in.MaxChannels,
	})
	if err != nil {
		return dvr.Dvr{}, grpcdbshared.MapGRPCError(err)
	}
	d := resp.GetDvr()
	if d == nil {
		return dvr.Dvr{}, fmt.Errorf("missing dvr in response")
	}
	return r.GetDvr(ctx, rctx, d.Id)
}

func (r *Repository) UpdateDvr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64, patch dvr.DvrPatch) (dvr.Dvr, error) {
	req := &catalogpb.UpdateDvrRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		DvrId:   dvrID,
	}
	req.Name = patch.Name
	req.Description = patch.Description
	req.CondominiumId = patch.CondominiumID
	req.ClearCondominium = patch.ClearCondominium
	req.IpAddress = patch.IPAddress
	req.Port = patch.Port
	req.Username = patch.Username
	req.Password = patch.Password
	req.Manufacturer = patch.Manufacturer
	req.Model = patch.Model
	req.FirmwareVersion = patch.FirmwareVersion
	req.SerialNumber = patch.SerialNumber
	if patch.Status != nil {
		st := grpcdbshared.ToCommonDvrStatus(*patch.Status)
		req.Status = &st
	}
	req.MaxChannels = patch.MaxChannels

	resp, err := r.client.Catalog.UpdateDvr(ctx, req)
	if err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.FailedPrecondition && st.Message() == "dvr_condominium_in_use" {
			return dvr.Dvr{}, interfaces.ErrDvrCondominiumInUse
		}
		return dvr.Dvr{}, grpcdbshared.MapGRPCError(err)
	}
	if resp.GetDvr() == nil {
		return dvr.Dvr{}, fmt.Errorf("missing dvr in response")
	}
	// Older Database releases accepted the patch without applying the association.
	if (patch.ClearCondominium && resp.Dvr.CondominiumId != 0) ||
		(patch.CondominiumID != nil && resp.Dvr.CondominiumId != *patch.CondominiumID) {
		return dvr.Dvr{}, interfaces.ErrDvrCondominiumInUse
	}
	return r.GetDvr(ctx, rctx, resp.Dvr.Id)
}

func (r *Repository) DeleteDvr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) (bool, error) {
	resp, err := r.client.Catalog.DeleteDvr(ctx, &catalogpb.DeleteDvrRequest{
		Context: grpcdbshared.ToCommonRequestContext(rctx),
		DvrId:   dvrID,
	})
	if err != nil {
		return false, grpcdbshared.MapGRPCError(err)
	}
	return resp.GetDeleted(), nil
}
