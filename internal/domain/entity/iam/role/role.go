package role

import (
	"errors"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/validation"
)

type Role struct {
	ID                  uint64
	Name                string              `valid:"required,stringlength(1|50)"`
	Description         string              `valid:"stringlength(0|255)"`
	Status              status.EntityStatus `valid:"in(active|inactive)"`
	DelegatedAssignable bool
	CreatedAt           time.Time
}

func NewRole(name string) (*Role, error) {
	r := &Role{Name: name, Status: status.EntityStatusActive}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Role) normalize() {
	r.Name = strings.TrimSpace(r.Name)
	r.Description = strings.TrimSpace(r.Description)

	s := strings.ToLower(strings.TrimSpace(string(r.Status)))
	r.Status = status.EntityStatus(s)
	if r.Status == "" || r.Status == status.EntityStatusUnspecified {
		r.Status = status.EntityStatusActive
	}
}

func (r *Role) Validate() error {
	if r == nil {
		return errors.New("role is nil")
	}
	r.normalize()
	if err := (validation.Govalidator{}).ValidateStruct(r); err != nil {
		return err
	}
	return nil
}
