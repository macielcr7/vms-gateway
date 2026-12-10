package dvr

import (
	"errors"
	"testing"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/validation"
)

func TestNormalizeManufacturer_AliasesIntelbrasAsDahua(t *testing.T) {
	if got := NormalizeManufacturer(" Intelbras "); got != ManufacturerDahua {
		t.Fatalf("manufacturer=%q want %q", got, ManufacturerDahua)
	}
	if got := NormalizeManufacturer("Dahua/Intelbras"); got != ManufacturerDahua {
		t.Fatalf("manufacturer=%q want %q", got, ManufacturerDahua)
	}
}

func TestValidateManufacturer_RejectsUnsupportedValue(t *testing.T) {
	err := ValidateManufacturer("generic")
	if err == nil {
		t.Fatalf("expected error")
	}
	if !errors.Is(err, validation.ErrValidation) {
		t.Fatalf("expected validation error, got %v", err)
	}
}
