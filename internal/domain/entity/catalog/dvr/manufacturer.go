package dvr

import (
	"strings"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/validation"
)

const (
	ManufacturerDahua     = "dahua"
	ManufacturerHikvision = "hikvision"
)

const (
	manufacturerAliasIntelbras         = "intelbras"
	manufacturerAliasDahuaIntelbras    = "dahua/intelbras"
	manufacturerAliasDahuaIntelbrasAlt = "dahua-intelbras"
)

func NormalizeManufacturer(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))

	switch normalized {
	case ManufacturerDahua, manufacturerAliasIntelbras, manufacturerAliasDahuaIntelbras, manufacturerAliasDahuaIntelbrasAlt:
		return ManufacturerDahua
	case ManufacturerHikvision:
		return ManufacturerHikvision
	default:
		return normalized
	}
}

func IsSupportedManufacturer(value string) bool {
	switch NormalizeManufacturer(value) {
	case ManufacturerDahua, ManufacturerHikvision:
		return true
	default:
		return false
	}
}

func ValidateManufacturer(value string) error {
	if IsSupportedManufacturer(value) {
		return nil
	}

	return validation.ValidationError{
		Fields: []validation.FieldError{{
			Field:   "manufacturer",
			Message: "must be dahua or hikvision",
		}},
	}
}
