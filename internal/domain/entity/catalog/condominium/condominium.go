package condominium

import (
	"errors"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/validation"
)

type Status string

const (
	StatusUnspecified Status = ""
	StatusActive      Status = "active"
	StatusInactive    Status = "inactive"
)

type Condominium struct {
	ID        uint64
	Name      string `valid:"required,stringlength(1|100)"`
	Address   string `valid:"stringlength(0|255)"`
	Status    Status `valid:"in(active|inactive)"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Patch struct {
	Name    *string
	Address *string
	Status  *Status
}

func (c *Condominium) normalize() {
	c.Name = strings.TrimSpace(c.Name)
	c.Address = strings.TrimSpace(c.Address)

	status := Status(strings.ToLower(strings.TrimSpace(string(c.Status))))
	if status == StatusUnspecified {
		status = StatusActive
	}
	c.Status = status
}

func (c *Condominium) Validate() error {
	if c == nil {
		return errors.New("condominium is nil")
	}
	c.normalize()
	return (validation.Govalidator{}).ValidateStruct(struct {
		Name    string `valid:"required,stringlength(1|100)"`
		Address string `valid:"stringlength(0|255)"`
		Status  string `valid:"in(active|inactive)"`
	}{
		Name:    c.Name,
		Address: c.Address,
		Status:  string(c.Status),
	})
}

func (p *Patch) Normalize() {
	if p == nil {
		return
	}
	if p.Name != nil {
		value := strings.TrimSpace(*p.Name)
		p.Name = &value
	}
	if p.Address != nil {
		value := strings.TrimSpace(*p.Address)
		p.Address = &value
	}
	if p.Status != nil {
		value := Status(strings.ToLower(strings.TrimSpace(string(*p.Status))))
		p.Status = &value
	}
}

func (p Patch) Validate() error {
	if p.Name != nil {
		if err := (validation.Govalidator{}).ValidateStruct(struct {
			Name string `valid:"required,stringlength(1|100)"`
		}{Name: *p.Name}); err != nil {
			return err
		}
	}
	if p.Address != nil {
		if err := (validation.Govalidator{}).ValidateStruct(struct {
			Address string `valid:"stringlength(0|255)"`
		}{Address: *p.Address}); err != nil {
			return err
		}
	}
	if p.Status != nil {
		if err := (validation.Govalidator{}).ValidateStruct(struct {
			Status string `valid:"required,in(active|inactive)"`
		}{Status: string(*p.Status)}); err != nil {
			return err
		}
	}
	return nil
}
