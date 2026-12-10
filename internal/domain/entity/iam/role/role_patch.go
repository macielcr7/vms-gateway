package role

import "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"

type RolePatch struct {
	Name                *string
	Description         *string
	Status              *status.EntityStatus
	DelegatedAssignable *bool
}
