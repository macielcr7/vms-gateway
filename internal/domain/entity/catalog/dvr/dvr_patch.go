package dvr

import "github.com/macielcr7/vms-gateway/internal/domain/entity/validation"

type DvrPatch struct {
	Name             *string
	Description      *string
	CondominiumID    *uint64
	ClearCondominium bool
	IPAddress        *string
	Port             *uint32
	Username         *string
	Password         *string
	Manufacturer     *string
	Model            *string
	FirmwareVersion  *string
	SerialNumber     *string
	Status           *DvrStatus
	MaxChannels      *uint32
}

func (p *DvrPatch) Normalize() {
	if p == nil || p.Manufacturer == nil {
		return
	}

	value := NormalizeManufacturer(*p.Manufacturer)
	p.Manufacturer = &value
}

func (p DvrPatch) Validate() error {
	if p.ClearCondominium && p.CondominiumID != nil {
		return validation.ValidationError{Fields: []validation.FieldError{{
			Field: "clear_condominium", Message: "cannot be combined with condominium_id",
		}}}
	}
	if p.Manufacturer == nil {
		return nil
	}
	if *p.Manufacturer == "" {
		return validation.ValidationError{
			Fields: []validation.FieldError{{
				Field:   "manufacturer",
				Message: "required",
			}},
		}
	}
	return ValidateManufacturer(*p.Manufacturer)
}
