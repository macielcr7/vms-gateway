package rolepermission

import (
	"errors"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/validation"
)

type RolePermission struct {
	ID           uint64
	RoleID       uint64 `valid:"required"`
	PermissionID uint64 `valid:"required"`
	GrantedBy    uint64
	CreatedAt    time.Time
}

func (rp *RolePermission) Validate() error {
	if rp == nil {
		return errors.New("role_permission is nil")
	}
	return (validation.Govalidator{}).ValidateStruct(rp)
}
