package role

import (
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/role"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func toOpenAPIRole(r role.Role) openapi.Role {
	out := openapi.Role{
		Id:                  int64(r.ID),
		Name:                r.Name,
		Status:              openapi.RoleStatus(r.Status),
		DelegatedAssignable: r.DelegatedAssignable,
	}
	out.Description = shared.StringPtrIfNonEmpty(r.Description)
	out.CreatedAt = shared.TimePtrIfNonZero(r.CreatedAt)
	return out
}
