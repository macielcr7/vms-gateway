package rolepermission

import (
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role_permission"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func toOpenAPIRolePermission(rp rolepermission.RolePermission) openapi.RolePermission {
	out := openapi.RolePermission{
		Id:           int64(rp.ID),
		RoleId:       int64(rp.RoleID),
		PermissionId: int64(rp.PermissionID),
	}
	if rp.GrantedBy != 0 {
		v := int64(rp.GrantedBy)
		out.GrantedBy = &v
	}
	out.CreatedAt = shared.TimePtrIfNonZero(rp.CreatedAt)
	return out
}
