package vmsops

import (
	"context"
	"sort"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	dvrentity "github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

const desiredPreloadDvrsPerPage uint32 = 100

func (u Usecase) ListDesiredPreloadDvrs(ctx context.Context, rctx requestcontext.RequestContext) ([]dvrentity.Dvr, error) {
	if u.Dvrs == nil {
		return nil, interfaces.ErrUnavailable
	}

	ctx = withTimeout(ctx, u.GlobalTimeout)
	defer func() { cancelTimeout(ctx) }()

	suspended, err := u.preloadSuspensions(ctx, rctx)
	if err != nil {
		return nil, err
	}
	page := uint32(1)
	out := make([]dvrentity.Dvr, 0)

	for {
		dvrs, meta, err := u.Dvrs.ListDvrs(ctx, rctx, pagination.Pagination{
			Page:    page,
			PerPage: desiredPreloadDvrsPerPage,
		}, "", "")
		if err != nil {
			return nil, err
		}
		if len(dvrs) == 0 {
			break
		}

		for _, listedDvr := range dvrs {
			if u.AutomaticDVRIDs != nil && !u.AutomaticDVRIDs[listedDvr.ID] {
				continue
			}
			if blockedAt, ok := suspended[listedDvr.ID]; ok && !listedDvr.UpdatedAt.After(blockedAt) {
				continue
			}
			if listedDvr.Status == dvrentity.DvrStatusOffline || listedDvr.Status == dvrentity.DvrStatusInactive {
				continue
			}

			runtimeDvr, err := u.Dvrs.GetDvrRuntime(ctx, rctx, listedDvr.ID)
			if err != nil {
				return nil, err
			}
			runtimeDvr.Manufacturer = dvrentity.NormalizeManufacturer(runtimeDvr.Manufacturer)

			out = append(out, runtimeDvr)
		}

		if meta.PerPage == 0 || uint64(meta.Page)*uint64(meta.PerPage) >= meta.Total {
			break
		}
		page++
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})

	return out, nil
}
