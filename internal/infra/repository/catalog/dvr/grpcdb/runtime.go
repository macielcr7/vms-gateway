package grpcdb

import (
	"context"
	"fmt"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	corepb "github.com/macielcr7/vms-proto-go/gen/database/core"
)

func (r *Repository) GetDvrRuntime(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64) (dvr.Dvr, error) {
	return r.getDvr(ctx, rctx, dvrID, true)
}

func (r *Repository) getDvr(ctx context.Context, rctx requestcontext.RequestContext, dvrID uint64, includeCredentials bool) (dvr.Dvr, error) {
	resp, err := r.client.Core.GetDvr(ctx, &corepb.GetDvrRequest{
		Context:            grpcdbshared.ToCommonRequestContext(rctx),
		DvrId:              dvrID,
		IncludeCredentials: includeCredentials,
	})
	if err != nil {
		return dvr.Dvr{}, grpcdbshared.MapGRPCError(err)
	}
	d := resp.GetDvr()
	if d == nil {
		return dvr.Dvr{}, fmt.Errorf("missing dvr in response")
	}
	return dvr.Dvr{
		ID:              d.Id,
		Name:            d.Name,
		Description:     d.Description,
		CondominiumID:   d.CondominiumId,
		IPAddress:       d.IpAddress,
		Port:            d.Port,
		Username:        d.Username,
		Password:        d.Password,
		Manufacturer:    dvr.NormalizeManufacturer(d.Manufacturer),
		Model:           d.Model,
		FirmwareVersion: d.FirmwareVersion,
		SerialNumber:    d.SerialNumber,
		Status:          grpcdbshared.ToPortsDvrStatus(d.Status),
		MaxChannels:     d.MaxChannels,
		CreatedAt:       grpcdbshared.TsToTime(d.CreatedAt),
		UpdatedAt:       grpcdbshared.TsToTime(d.UpdatedAt),
	}, nil
}
