package permission

import "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"

type PermissionPatch struct {
	Permission  *string
	Description *string
	Status      *status.EntityStatus
}
