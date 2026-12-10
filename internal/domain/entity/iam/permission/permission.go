package permission

import (
	"errors"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/validation"
)

type Permission struct {
	ID          uint64
	Permission  string              `valid:"required,stringlength(1|100)"`
	Description string              `valid:"stringlength(0|255)"`
	Status      status.EntityStatus `valid:"in(active|inactive)"`
	CreatedAt   time.Time
}

func NewPermission(permission string) (*Permission, error) {
	p := &Permission{Permission: permission, Status: status.EntityStatusActive}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Permission) normalize() {
	p.Permission = strings.TrimSpace(p.Permission)
	p.Description = strings.TrimSpace(p.Description)

	s := strings.ToLower(strings.TrimSpace(string(p.Status)))
	p.Status = status.EntityStatus(s)
	if p.Status == "" || p.Status == status.EntityStatusUnspecified {
		p.Status = status.EntityStatusActive
	}
}

func (p *Permission) Validate() error {
	if p == nil {
		return errors.New("permission is nil")
	}
	p.normalize()
	if err := (validation.Govalidator{}).ValidateStruct(p); err != nil {
		return err
	}
	return nil
}
