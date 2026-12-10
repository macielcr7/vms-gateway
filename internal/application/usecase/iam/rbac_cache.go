package iam

import (
	"context"
	"sort"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
)

const permissionRoleLookupPerPage uint32 = 1000

func (u Usecase) invalidateRBACRoles(roleIDs ...uint64) {
	if u.RBACCache == nil {
		return
	}

	unique := uniqueRoleIDs(roleIDs...)
	if len(unique) == 0 {
		return
	}

	u.RBACCache.InvalidateRoles(unique...)
}

func (u Usecase) invalidateAllRBAC() {
	if u.RBACCache == nil {
		return
	}
	u.RBACCache.InvalidateAll()
}

func uniqueRoleIDs(roleIDs ...uint64) []uint64 {
	if len(roleIDs) == 0 {
		return nil
	}

	seen := make(map[uint64]struct{}, len(roleIDs))
	out := make([]uint64, 0, len(roleIDs))
	for _, roleID := range roleIDs {
		if roleID == 0 {
			continue
		}
		if _, ok := seen[roleID]; ok {
			continue
		}
		seen[roleID] = struct{}{}
		out = append(out, roleID)
	}

	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (u Usecase) listAffectedRoleIDsForPermission(ctx context.Context, rctx requestcontext.RequestContext, permissionID uint64) ([]uint64, bool) {
	if u.RolePermissions == nil {
		return nil, false
	}

	roleIDs := make(map[uint64]struct{})
	page := uint32(1)
	fetched := uint64(0)

	for {
		items, meta, err := u.RolePermissions.ListRolePermissions(ctx, rctx, pagination.Pagination{
			Page:    page,
			PerPage: permissionRoleLookupPerPage,
		}, 0, permissionID)
		if err != nil {
			return nil, false
		}

		for _, item := range items {
			if item.RoleID != 0 {
				roleIDs[item.RoleID] = struct{}{}
			}
		}
		fetched += uint64(len(items))

		if len(items) == 0 {
			break
		}

		perPage := meta.PerPage
		if perPage == 0 {
			perPage = permissionRoleLookupPerPage
		}
		if meta.Total > 0 {
			if fetched >= meta.Total {
				break
			}
		} else if len(items) < int(perPage) {
			break
		}
		page++
	}

	out := make([]uint64, 0, len(roleIDs))
	for roleID := range roleIDs {
		out = append(out, roleID)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, true
}
