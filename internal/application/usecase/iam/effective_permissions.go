package iam

import (
	"context"
	"slices"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
)

func (u Usecase) ListEffectivePermissions(ctx context.Context, rctx requestcontext.RequestContext, roleID uint64) ([]string, error) {
	if u.RolePermissions == nil {
		return nil, nil
	}

	direct, err := u.RolePermissions.ListPermissionsForRole(ctx, rctx, roleID)
	if err != nil {
		return nil, err
	}

	return buildEffectivePermissions(direct), nil
}

func buildEffectivePermissions(direct map[string]struct{}) []string {
	if len(direct) == 0 {
		return nil
	}

	permissions := make([]string, 0, len(direct))
	for permission := range direct {
		permissions = append(permissions, permission)
	}
	slices.Sort(permissions)
	return permissions
}
