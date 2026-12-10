package permission

import (
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/permission"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func toOpenAPIPermission(p permission.Permission) openapi.Permission {
	out := openapi.Permission{
		Id:         int64(p.ID),
		Permission: p.Permission,
		Status:     openapi.PermissionStatus(p.Status),
	}
	out.Description = shared.StringPtrIfNonEmpty(p.Description)
	out.CreatedAt = shared.TimePtrIfNonZero(p.CreatedAt)
	return out
}
